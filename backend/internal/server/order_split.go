package server

// ══════════════════════════════════════════════════════════════════════
// **«صاروا طلبين» وأجرةُ المنطقة** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — `orders/order_split.go`، `orders/zone_fee.go`
// ══════════════════════════════════════════════════════════════════════
//
//	POST   /driver/orders/{id}/split                 الكابتن يطلب «صاروا طلبين» — والأجرةُ تنتظر الإدارة
//	DELETE /driver/orders/{id}/split                 «رجع طلب واحد»: يسحب المعلّقَ أو يُرجع الأجرةَ فوراً
//	GET    /admin/split-requests?status=pending|all  طلباتُ الكباتن
//	POST   /admin/split-requests/{id}/approve|reject الإدارةُ تقرّر — بقدرة «تعديل الأجرة» نفسِها
//	POST   /admin/ops-map/coverage/{id}/fee          أجرةُ المنطقة `{"zone_fee": 150}`، وصفرٌ: بلا أجرة
//
// وفي الواتساب: الموظّفُ يكتب «صاروا طلبين» أو «طلب واحد» بمحادثة الزبون (`waSplitFromStaff`).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/servacode/rahalgo/backend/internal/authz"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/orders"
)

// splitBuildKey **أوّلُ نسخةِ كابتنٍ فيها الزرّ** — وما دونها لا يصلها حالُه.
const splitBuildKey = "drivers.split_request_build"

// splitFeeText **رسالةُ الزبون على الواتساب** (نصُّ المالك).
const splitFeeText = "صارت الأجرة %d ليرة"

// splitAllowed **أتعرف نسخةُ هذا النداء الزرّ؟**
func (s *Server) splitAllowed(r *http.Request) bool {
	kind, build := requestAppBuild(r)
	min := s.settings.GetInt(r.Context(), splitBuildKey)
	return kind == "driver" && min > 0 && int64(build) >= min
}

// attachSplitStates **يُلحق حالَ «صاروا طلبين» بطلبات الكابتن الحيّة** — للنسخة التي تعرف الزرّ وحدَها.
func (s *Server) attachSplitStates(r *http.Request, list []driverOrder) error {
	if !s.splitAllowed(r) {
		return nil
	}
	ids := []string{}
	for i := range list {
		if list[i].ReturnTo == "" && !orders.IsTerminal(list[i].Status) {
			ids = append(ids, list[i].ID)
		}
	}
	got, err := s.orders.SplitStates(r.Context(), ids)
	if err != nil {
		return err
	}
	for i := range list {
		if st, ok := got[list[i].ID]; ok {
			st := st
			list[i].Split = &st
		}
	}
	return nil
}

// handleDriverSplitRequest `POST /driver/orders/{id}/split` — الطلبُ يذهب للإدارة، والمعلّقُ يرجع نفسه.
func (s *Server) handleDriverSplitRequest(w http.ResponseWriter, r *http.Request) {
	orderID := chi.URLParam(r, "id")
	if !isUUID(orderID) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	ctx := r.Context()
	uid := userIDFrom(r)
	req, created, err := s.orders.RequestSplit(ctx, uid, orderID)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if created {
		var number int64
		var name string
		_ = s.pg.QueryRow(ctx, `SELECT o.number, COALESCE(u.full_name, '') FROM orders o
			LEFT JOIN users u ON u.id = $2 WHERE o.id = $1`, orderID, uid).Scan(&number, &name)
		if s.notify != nil {
			s.notify.NotifyCaps(ctx, []string{string(authz.OrdersIntervene)}, notifications.Input{
				Kind: notifications.KindOrder, Title: "طلب «صاروا طلبين»",
				Body:   strings.TrimSpace(fmt.Sprintf("طلب #%d — %s", number, name)),
				Entity: "order", EntityID: orderID, Href: "/dashboard/split-requests",
			})
		}
		s.audit(r, "driver.split_requested", "order", orderID, map[string]any{"number": number})
	}
	s.touch("order", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"request": req})
}

// handleDriverSplitUndo `DELETE /driver/orders/{id}/split` — «رجع طلب واحد». طلبٌ معلّقٌ يُسحب، وطلبٌ صار
// طلبين يرجع فوراً بلا موافقة (يُنزل الأجرة).
func (s *Server) handleDriverSplitUndo(w http.ResponseWriter, r *http.Request) {
	orderID := chi.URLParam(r, "id")
	if !isUUID(orderID) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	ctx := r.Context()
	uid := userIDFrom(r)
	if err := s.orders.DriverOwnsOpenOrder(ctx, uid, orderID); err != nil {
		s.respondErr(w, err)
		return
	}
	cancelled, err := s.orders.CancelSplitRequest(ctx, uid, orderID)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if cancelled {
		s.touch("order", "ops")
		httpx.JSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	res, err := s.orders.ApplySplit(ctx, uid, orderID, false)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	s.audit(r, "driver.split_reverted", "order", orderID, map[string]any{
		"number": res.Number, "old_fee": res.OldFee, "new_fee": res.NewFee, "extra": res.Extra,
	})
	s.afterSplit(ctx, res)
	httpx.JSON(w, http.StatusOK, map[string]any{"split": res})
}

// handleAdminSplitRequests `GET /admin/split-requests?status=pending|all`.
func (s *Server) handleAdminSplitRequests(w http.ResponseWriter, r *http.Request) {
	list, err := s.orders.ListSplitRequests(r.Context(), r.URL.Query().Get("status") == "all")
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"requests": list})
}

// handleAdminSplitDecide `POST /admin/split-requests/{id}/approve|reject` — `{"note": "…"}`.
func (s *Server) handleAdminSplitDecide(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if !isUUID(id) {
			s.respondErr(w, orders.ErrSplitRequestNotFound)
			return
		}
		req, err := decode[struct {
			Note string `json:"note"`
		}](r)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		ctx := r.Context()
		note := clip(strings.TrimSpace(req.Note), 300)
		res, orderID, driverID, err := s.orders.DecideSplitRequest(ctx, userIDFrom(r), id, approve, note)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		var number int64
		_ = s.pg.QueryRow(ctx, `SELECT number FROM orders WHERE id = $1`, orderID).Scan(&number)
		action := "ops.split_rejected"
		meta := map[string]any{"request": id, "number": number, "note": note, "driver_id": driverID}
		if approve {
			action = "ops.split_approved"
			meta["old_fee"], meta["new_fee"], meta["extra"] = res.OldFee, res.NewFee, res.Extra
			s.afterSplit(ctx, res)
		} else if driverID != "" && s.notify != nil {
			body := fmt.Sprintf("طلب #%d: الإدارة رفضت «صاروا طلبين» والأجرة متل ما هي", number)
			if note != "" {
				body += " — " + note
			}
			s.notify.Notify(ctx, notifications.Input{
				UserID: driverID, Kind: notifications.KindOrder, Title: "انرفض طلب «صاروا طلبين»", Body: body,
				Entity: "order", EntityID: orderID, Href: "/portal", Apps: []string{notifications.AppDriver},
			})
		}
		s.audit(r, action, "order", orderID, meta)
		s.touch("order", "ops")
		httpx.JSON(w, http.StatusOK, map[string]any{"status": map[bool]string{true: "approved", false: "rejected"}[approve], "split": res})
	}
}

// afterSplit **ما بعد تبديل الأجرة** — زبونُ الواتساب برسالة («صارت الأجرة N ليرة»)، وزبونُ التطبيق
// والكابتنُ بإشعارات «تعديل الأجرة» نفسِها (`feeEditTrailTx`).
func (s *Server) afterSplit(ctx context.Context, res *orders.SplitResult) {
	if res == nil {
		return
	}
	s.touch("order", "ops")
	if res.Origin == "whatsapp" && strings.TrimSpace(res.RecipientPhone) != "" {
		s.sendText(context.WithoutCancel(ctx), res.RecipientPhone, fmt.Sprintf(splitFeeText, res.CustomerFee))
	}
}

// ── الواتساب: الموظّفُ يكتب بمحادثة الزبون ───────────────────────────────

// waSplitWords **«صاروا طلبين» تشعل و«طلب واحد» تُطفئ** — بلا تشكيلٍ ولا علامات.
func waSplitCommand(text string) (on bool, ok bool) {
	t := strings.TrimSpace(strings.Trim(strings.TrimSpace(text), "؟?!.،, "))
	t = strings.Join(strings.Fields(t), " ")
	switch normArabic(t) {
	case normArabic("صاروا طلبين"), normArabic("صارو طلبين"):
		return true, true
	case normArabic("طلب واحد"):
		return false, true
	}
	return false, false
}

// waSplitFromStaff **رسالةٌ كتبها موظّفٌ من هاتف الرقم بمحادثة زبون** — فإن كانت «صاروا طلبين» أو «طلب
// واحد» وقعت على طلبه المفتوح الوحيد بلا موافقة، **ثمّ يصله «صارت الأجرة N ليرة».** وما لا يقع (لا طلب،
// أكثرُ من طلب، أجرةٌ يدويّة، طلبٌ سُلّم) يُقال للمكتب بإشعارٍ ولا يُكتب للزبون شيء.
func (s *Server) waSplitFromStaff(ctx context.Context, from, text string) bool {
	on, ok := waSplitCommand(text)
	if !ok {
		return false
	}
	phone, valid := identity.NormalizePhone(from)
	if !valid {
		return true
	}
	note := func(body string) {
		if s.notify != nil {
			s.notify.NotifyOps(ctx, notifications.Input{
				Kind: notifications.KindOrder, Title: "«" + strings.TrimSpace(text) + "» ما انطبقت",
				Body: phone + " — " + body, Href: "/dashboard/orders",
			})
		}
	}
	rows, err := s.pg.Query(ctx, `
		SELECT o.id::text FROM orders o
		  LEFT JOIN users u ON u.id = o.customer_id
		 WHERE o.delivered_at IS NULL AND o.closed_at IS NULL
		   AND o.status NOT IN ('delivered', 'rejected', 'cancelled', 'failed', 'refunded')
		   AND (o.recipient_phone = $1 OR (o.origin = 'whatsapp' AND o.pickup_phone = $1) OR u.phone = $1)
		 LIMIT 3`, phone)
	if err != nil {
		s.logger.Warn("صاروا طلبين: البحث سقط", "error", err)
		return true
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	switch len(ids) {
	case 0:
		note("ما في طلب مفتوح لهالرقم — ما تغيّرت أجرة")
		return true
	case 1:
	default:
		note("في أكتر من طلب مفتوح لهالرقم — عدّلوا الأجرة من صفحة الطلب")
		return true
	}
	actor, err := s.waOwner(ctx, s.pg)
	if err != nil {
		actor = ""
	}
	res, err := s.orders.ApplySplit(ctx, actor, ids[0], on)
	if err != nil {
		var ae *httpx.AppError
		reason := "صار خطأ — عدّلوا الأجرة من صفحة الطلب"
		if errors.As(err, &ae) {
			switch ae.Code {
			case orders.ErrFeeManualLocked.Code:
				reason = "الأجرة معدّلة باليد — ما تغيّرت"
			case orders.ErrSplitAlready.Code:
				reason = "الطلب صار طلبين من قبل"
			case orders.ErrSplitNone.Code:
				reason = "الطلب طلب واحد أصلاً"
			case orders.ErrSplitNoExtra.Code:
				reason = "رسم المتجر الإضافي صفر بالإعدادات — ما في زيادة"
			case orders.ErrOrderEditClosed.Code:
				reason = "الطلب خلص — ما بيتعدّل"
			case orders.ErrSplitNotApplicable.Code, orders.ErrFeeEditNotAgreed.Code:
				reason = "أجرة الطلب الخاص لسّا ما توثّقت"
			}
		}
		note(reason)
		return true
	}
	action := "ops.split_whatsapp_off"
	if on {
		action = "ops.split_whatsapp_on"
	}
	if err := s.auditTx(ctx, s.pg, waActorRequest(ctx, actor), action, "order", ids[0], map[string]any{
		"number": res.Number, "old_fee": res.OldFee, "new_fee": res.NewFee, "extra": res.Extra, "phone": phone,
	}); err != nil {
		s.logger.Warn("صاروا طلبين: التدقيق سقط", "error", err)
	}
	if res.RecipientPhone == "" || res.Origin != "whatsapp" {
		res.RecipientPhone, res.Origin = phone, "whatsapp"
	}
	s.afterSplit(ctx, res)
	return true
}

// ── أجرةُ المنطقة من شاشة المناطق ─────────────────────────────────────────

// handleZoneFee `POST /admin/ops-map/coverage/{id}/fee` — `{"zone_fee": 150}`، وصفرٌ: بلا أجرة خاصّة.
func (s *Server) handleZoneFee(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !isUUID(id) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	req, err := decode[struct {
		ZoneFee *int64 `json:"zone_fee"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if req.ZoneFee == nil || *req.ZoneFee < 0 || *req.ZoneFee > 100_000 {
		s.respondErr(w, errValidation)
		return
	}
	var old int64
	err = s.pg.QueryRow(r.Context(), `
		WITH prev AS (SELECT zone_fee FROM delivery_zones WHERE id = $1)
		UPDATE delivery_zones SET zone_fee = $2 WHERE id = $1 RETURNING (SELECT zone_fee FROM prev)`,
		id, *req.ZoneFee).Scan(&old)
	if err != nil {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	s.audit(r, "admin.zone_fee", "zone", id, map[string]any{"from": old, "to": *req.ZoneFee})
	s.touch("zones", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "zone_fee": *req.ZoneFee})
}

// zoneFeeNotice **وصل موقعُ زبون الواتساب فصارت أجرتُه أجرةَ منطقته** — «صارت الأجرة N ليرة».
//
// **و`held`: الطلبُ كان ينتظر الموقع** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — لم يسمع الزبونُ بأجرةٍ قبلها، فالرسالةُ
// تقولها أوّلَ مرّة (`waZoneFeeFirstText`). **وتصل من راسلنا**: في «أبعت أمانة» من البوت هو المرسِل
// (`pickup_phone`) لا المستلِم.
func (s *Server) zoneFeeNotice(ctx context.Context, orderID string, fee int64, held bool) {
	var phone string
	var number int64
	if err := s.pg.QueryRow(ctx, `
		SELECT COALESCE(CASE WHEN wa_bot AND wa_amanah AND amanah_direction = 'send' THEN pickup_phone
		                     ELSE recipient_phone END, ''), number
		  FROM orders WHERE id = $1 AND origin = 'whatsapp'`,
		orderID).Scan(&phone, &number); err != nil || strings.TrimSpace(phone) == "" {
		return
	}
	s.touch("order", "ops")
	text := fmt.Sprintf(splitFeeText, fee)
	if held {
		text = fmt.Sprintf(waZoneFeeFirstText, number, fee)
	}
	s.sendText(context.WithoutCancel(ctx), phone, text)
}

// waZoneFeeFirstText **أجرةُ التوصيل أوّلَ مرّة** — وصل الموقعُ والطلبُ كان ينتظره (قرارُ المالك ٢٠٢٦-١٢-٠٩).
const waZoneFeeFirstText = "وصل الموقع ✅ أجرة التوصيل لطلبك رقم #%d: %d ل.س."
