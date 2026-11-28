package server

// ══════════════════════════════════════════════════════════════════════
// **«الرقم هو اللي بيحدّد»** (قرارُ المالك ٢٠٢٦-١١-٢٨)
// ══════════════════════════════════════════════════════════════════════
//
// «إذا الرقم مسجّل عنّا بالتطبيق، سهّل عليه». **حسابُ زبونٍ برقمه** (`users.phone` أو
// `users.whatsapp_phone`، ودورُ `customer`) — يقرؤه بابان:
//
//	بوتُ الواتساب   يرحّب باسمه، ويعرض عناوينه المحفوظة مكانَ «أرسل موقعك» (`wa_bot_menu.go`)
//	نموذجُ اللوحة   `GET /admin/whatsapp-orders/lookup?phone=` — اسمُه وعددُ طلباته المسلَّمة
//	                ورصيدُه ودينُه وعناوينُه (بقدرة `orders.whatsapp`، والحقولُ في `qa.WALookupFields`)
//
// **ورقمٌ لا حسابَ له ⇒ `{found:false}`** — ولا شيءَ غيرُه.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/identity"
)

// phoneCustomerMaxAddrs **سقفُ العناوين المعروضة** — ثمانيةٌ و«موقع جديد» تاسعاً، فالأرقامُ خانةٌ واحدة.
const phoneCustomerMaxAddrs = 8

// savedAddr **عنوانٌ محفوظ** — تسميتُه ونصُّه ونقطتُه.
type savedAddr struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Text  string  `json:"address_text"`
	Lat   float64 `json:"lat"`
	Lng   float64 `json:"lng"`
}

// phoneCustomer **زبونٌ برقمه.**
type phoneCustomer struct {
	ID        string
	Name      string
	Addresses []savedAddr
}

// customerByPhone **حسابُ الزبون الفعّال بهذا الرقم** — و`nil` بلا خطأ إن لم يكن.
//
// **رقمُ الحساب قبل رقم الواتساب** إن اختلف صاحباهما، **والمحذوفُ والموقوفُ ليسا حساباً.**
func (s *Server) customerByPhone(ctx context.Context, q dbtx.Querier, phone string) (*phoneCustomer, error) {
	if strings.TrimSpace(phone) == "" {
		return nil, nil
	}
	c := &phoneCustomer{}
	err := q.QueryRow(ctx, `
		SELECT u.id::text, COALESCE(u.full_name, '')
		  FROM users u
		 WHERE (u.phone = $1 OR u.whatsapp_phone = $1)
		   AND u.deleted_at IS NULL AND u.status = 'active'
		   AND EXISTS (SELECT 1 FROM user_roles ur WHERE ur.user_id = u.id AND ur.role_code = 'customer')
		 ORDER BY (u.phone = $1) DESC, u.created_at
		 LIMIT 1`, phone).Scan(&c.ID, &c.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Name = strings.TrimSpace(c.Name)
	rows, err := q.Query(ctx, `
		SELECT id::text, label, address_text, ST_Y(location::geometry), ST_X(location::geometry)
		  FROM user_addresses WHERE user_id = $1::uuid
		 ORDER BY is_default DESC, created_at DESC
		 LIMIT $2`, c.ID, phoneCustomerMaxAddrs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a savedAddr
		if err := rows.Scan(&a.ID, &a.Label, &a.Text, &a.Lat, &a.Lng); err != nil {
			return nil, err
		}
		c.Addresses = append(c.Addresses, a)
	}
	return c, rows.Err()
}

// firstName **الاسمُ الأوّل** — للترحيب.
func firstName(full string) string {
	f := strings.Fields(full)
	if len(f) == 0 {
		return ""
	}
	if utf8.RuneCountInString(f[0]) > 30 {
		return string([]rune(f[0])[:30])
	}
	return f[0]
}

// waLookupPerMinute **حدٌّ خفيف** — النموذجُ يسأل مرّةً بعد توقّف الكتابة، فستّون بالدقيقة لا يبلغها موظّف.
const waLookupPerMinute = 60

func (s *Server) waLookupAllowed(r *http.Request) bool {
	if s.rdb == nil {
		return true
	}
	key := "wa:lookup:rl:" + userIDFrom(r)
	n, err := s.rdb.Incr(r.Context(), key).Result()
	if err != nil {
		return true // عطلُ الكاش لا يعطّل النموذج
	}
	if n == 1 {
		s.rdb.Expire(r.Context(), key, time.Minute)
	}
	return n <= waLookupPerMinute
}

// handleWhatsAppLookup `GET /admin/whatsapp-orders/lookup?phone=` — **زبونٌ بالرقم للنموذج.**
//
// **هذه الحقولُ ولا غيرُها** (`qa.WALookupFields`): الاسمُ وعددُ الطلبات المسلَّمة والرصيدُ المتاحُ والدينُ
// والعناوينُ المحفوظة. ورقمٌ غيرُ صالحٍ أو بلا حساب ⇒ `{found:false}`.
func (s *Server) handleWhatsAppLookup(w http.ResponseWriter, r *http.Request) {
	if !s.waLookupAllowed(r) {
		s.respondErr(w, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "errors.rate_limited"))
		return
	}
	notFound := map[string]any{"found": false}
	phone, ok := identity.NormalizePhone(r.URL.Query().Get("phone"))
	if !ok {
		httpx.JSON(w, http.StatusOK, notFound)
		return
	}
	ctx := r.Context()
	c, err := s.customerByPhone(ctx, s.pg, phone)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if c == nil {
		httpx.JSON(w, http.StatusOK, notFound)
		return
	}
	// **الطلباتُ المسلَّمة** — طلباتُ حسابه، وطلباتُ الواتساب التي كان رقمُه مستلِمَها.
	var delivered int64
	if err := s.pg.QueryRow(ctx, `
		SELECT count(*) FROM orders
		 WHERE status = 'delivered'
		   AND (customer_id = $1::uuid OR (customer_id IS NULL AND origin = 'whatsapp' AND recipient_phone = $2))`,
		c.ID, phone).Scan(&delivered); err != nil {
		s.respondErr(w, err)
		return
	}
	layers, err := s.wallet.LayersOf(ctx, c.ID)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	_, debt, err := s.myDebts(ctx, c.ID)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	addrs := c.Addresses
	if addrs == nil {
		addrs = []savedAddr{}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"found":            true,
		"name":             c.Name,
		"delivered_orders": delivered,
		"wallet_balance":   layers.Available,
		"debt_total":       debt,
		"addresses":        addrs,
	})
}
