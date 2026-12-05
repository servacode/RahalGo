// Package catalog الفئات الديناميكية والمتاجر.
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/pricing"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/media"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/settings"
)

var (
	ErrCategoryInvalid = httpx.NewError(http.StatusBadRequest, "invalid_category", "errors.invalid_category")
	ErrNameRequired    = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")

	// ErrSettlementWalletRemoved **«محفظة» شيلت** (قرارُ المالك ٢٠٢٦-١١-١٠، القرار ٩) — كلُّ المتاجر
	// نقداً عند الاستلام. **ورمزٌ خاصٌّ لا «طريقةٌ غيرُ صالحة»**: تطبيقُ متجرٍ قديمٌ ما زال يعرض الخيار،
	// فيُقال له السببُ لا «خطأ».
	ErrSettlementWalletRemoved = httpx.NewError(http.StatusBadRequest,
		"settlement_wallet_removed", "errors.settlement_wallet_removed")

	// ErrSettlementMethodInvalid طريقةُ التسويةِ نقدٌ أو محفظةٌ لا غير.
	ErrSettlementMethodInvalid = httpx.NewError(http.StatusBadRequest,
		"settlement_method_invalid", "errors.settlement_method_invalid")

	// ErrTransferReasonRequired **نقلُ المتجر بين مندوبَين يلزمه سبب.**
	//
	// **يحوّل النقلُ عمولةَ كلّ طلبٍ قادمٍ ونسبةَ الهدف** — فلا يُقبل صامتاً.
	ErrTransferReasonRequired = httpx.NewError(http.StatusBadRequest,
		"transfer_reason_required", "errors.transfer_reason_required")

	// ══════════════════════════════════════════════════════════════════
	// **ولا متجرَ بلا موضعٍ على الأرض**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٢: «نسوي دبّوس المتجر إلزامي مو اختياري عند
	//  فتح الحساب».)
	//
	// **وكان العمودُ يقبل الفراغ** — فيُفتح متجرٌ ويستقبل طلباتٍ **وهو
	// بلا نقطةٍ على الخريطة.** ووقع فعلاً: طلبٌ حقيقيٌّ (#1003) لم تظهر
	// للسائق مسافتُه **لأنّ متجرَه بلا دبّوس**، والمحرّكُ يردّ `-1` أي
	// «لا يُعرف».
	//
	// **وعليه يقوم كلُّ شيء**: المسافةُ التي يقرّر بها السائق · الخريطةُ
	// التي يمشي عليها · وتوزيعُ «الأقرب» نفسُه.
	ErrLocationRequired = httpx.NewError(http.StatusBadRequest,
		"merchant_location_required", "errors.merchant_location_required")
)

type Category struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sort_order"`
	Active    bool   `json:"active"`
}

type Merchant struct {
	ID string `json:"id"`
	// Number **رقمُ المتجر القصير** («#M-1045») — للوحة وحدَها (طلبُ المالك ٢٠٢٦-١٠-١٦).
	//
	// **متجران باسمٍ واحدٍ لا يُفرَّقان إلّا به.** وهذه البنيةُ لا تخرج إلّا
	// من أبواب الإدارة — **فلا يصل الرقمُ إلى تطبيقٍ ولا إلى زبون.**
	Number       int64   `json:"number"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	CategoryID   string  `json:"category_id"`
	CategoryName string  `json:"category_name"`
	CategoryIcon string  `json:"category_icon"`
	Phone        string  `json:"phone"`
	AddressText  string  `json:"address_text"`
	OwnerUserID  *string `json:"owner_user_id"`
	OwnerPhone   *string `json:"owner_phone"`
	// OwnerName **اسمُ صاحب المتجر** — يُعرض في نموذج التعديل فلا يُفتح فارغاً
	// (بلاغُ المالك ٢٠٢٦-١٠-٢٠: «اسم صاحب المتجر ما عم ينحفظ ويطلع وقت التعديل»).
	OwnerName     *string `json:"owner_name"`
	SalesRepPhone *string `json:"sales_rep_phone"`
	SalesRepCode  *string `json:"sales_rep_code"`
	// SalesRepName **اسمُ المندوب** — على بطاقة المتجر في اللوحة (قرارُ المالك ٢٠٢٦-١٠-٢٦).
	SalesRepName *string  `json:"sales_rep_name"`
	Lat          *float64 `json:"lat"`
	Lng          *float64 `json:"lng"`
	LogoURL      *string  `json:"logo_url"`
	LogoThumbURL *string  `json:"logo_thumb_url"`
	Status       string   `json:"status"`
	// Violations إلغاءاتُ المتجر داخل نافذة الحظر وبعد آخر عفو.
	//
	// **في القائمة لا في صفحةٍ منفصلة**: متجرٌ على ٤ من ٥ تتّصل به العملياتُ
	// فتنقذ الطرفين — **وعدّادٌ لا يُرى إلا بفتح صفحةٍ عدّادٌ لا يُقرأ.**
	Violations int `json:"violations"`
	// CommissionPct **تجاوزُ عمولة هذا المتجر** — و`null` تعني «اتبع العامّ».
	//
	// كان رقماً دائماً يُنسخ لحظةَ الإنشاء، **فتغييرُ المفتاح لا يمسّ متجراً
	// قائماً.** (الترحيل ٠٠٦٧.)
	//
	// **عددٌ صحيحٌ مقرَّبٌ نصفيّاً للعرض القديم** — والدقيقةُ بمنزلتين في
	// `commission_percent_exact` (قرارُ المالك ٢٠٢٦-١٠-١٨: «١٫٥٪»).
	CommissionPct   *int64            `json:"commission_percent"`
	CommissionExact *pricing.Percent2 `json:"commission_percent_exact"`
	EmergencyClosed bool              `json:"emergency_closed"`
	// AcceptsReturns أيستردّ بضاعةَ طلبٍ تعذّر تسليمُه — **وعليه يظهر زرُّ
	// «رُدّت إلى المتجر» في شاشة العمليات.**
	AcceptsReturns bool `json:"accepts_returns"`
	// DistrictID **منطقتُه الإداريّة** — تُقرأ في النموذج لتُعرض مختارةً.
	DistrictID *string `json:"district_id"`
	// District **«منطقة، محافظة»** — نصٌّ يُقرأ ولا يُخزَّن.
	//
	// **واسمٌ منسوخٌ في صفٍّ يشيخ حين يُعدَّل في مصدره.**
	District  string    `json:"district"`
	CreatedAt time.Time `json:"created_at"`
	// SettlementMethod طريقةُ تسويةِ مستحقّاتِ المتجر — `cash|wallet` (الأدمن وحدَه يغيّرها).
	SettlementMethod string `json:"settlement_method"`
	// Featured **متجرٌ مميّزٌ يظهر في شريط السوق** (قرارُ المالك ٢٠٢٦-١٠-١٨) —
	// و`FeaturedOrder` ترتيبُه فيه، الأصغرُ أوّلاً. **ولا حدَّ لعددها.**
	Featured      bool `json:"featured"`
	FeaturedOrder int  `json:"featured_order"`
	// UsesAmeen هل لدى المتجر برنامج الأمين (ترحيل 0514) — لا يظهر شيء منه بدونه.
	UsesAmeen bool `json:"uses_ameen"`
	// WaItemsEnabled مفتاح «أضف أصناف بصورة واتساب» لهذا المتجر (0531) — الافتراضي تشغيل.
	WaItemsEnabled bool `json:"wa_items_enabled"`
	// PriceMayChange «أسعاره ممكن تتغيّر» (0578، قرار المالك ٢٠٢٦-١٢-٠٦) — إعلامٌ للزبون فقط.
	PriceMayChange bool `json:"price_may_change"`
}

// ErrBadCommission **نسبةُ عمولةٍ خارجَ ٠–١٠٠ أو بأكثرَ من منزلتين.**
//
// **وكانت تسقط على قيد القاعدة بخطأٍ داخليّ** — والمالكُ لا يعرف أنّ العلّةَ في رقمه.
var ErrBadCommission = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")

// validCommission **من ٠ إلى ١٠٠ بمنزلتين** — و`-1` تمحو التجاوز في التعديل وحدَه.
func validCommission(p *pricing.Percent2, allowClear bool) error {
	if p == nil {
		return nil
	}
	if allowClear && *p == pricing.Pct(-1) {
		return nil
	}
	if *p < 0 || *p > pricing.Pct(100) {
		return ErrBadCommission
	}
	return nil
}

// ErrBadFeaturedOrder **ترتيبُ «متجر مميّز» خارجَ ٠–١٠٠٠٠.**
var ErrBadFeaturedOrder = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")

type MerchantPage struct {
	Merchants []Merchant `json:"merchants"`
	Total     int        `json:"total"`
	Page      int        `json:"page"`
	PerPage   int        `json:"per_page"`
}

type Service struct {
	db       *pgxpool.Pool
	identity *identity.Service
	// settings مفاتيحُ الهامش — **تُقرأ عند كلّ عرضٍ لا تُخزَّن**، فتغييرُ
	// المالك يظهر في القائمة فوراً بلا إعادة حسابِ ألف صنف.
	settings *settings.Store
}

func NewService(db *pgxpool.Pool, identitySvc *identity.Service) *Service {
	return &Service{db: db, identity: identitySvc}
}

// SetSettings يحقن مخزن الإعدادات (يُنادى مرّة عند الإقلاع).
func (s *Service) SetSettings(st *settings.Store) { s.settings = st }

// ---------- الفئات ----------

func (s *Service) ListCategories(ctx context.Context, activeOnly bool) ([]Category, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, name, icon, sort_order, active FROM categories
		WHERE NOT $1 OR active
		ORDER BY sort_order, name`, activeOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon, &c.SortOrder, &c.Active); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type CategoryInput struct {
	Name      *string `json:"name"`
	Icon      *string `json:"icon"`
	SortOrder *int    `json:"sort_order"`
	Active    *bool   `json:"active"`
}

func (s *Service) CreateCategory(ctx context.Context, actorID string, in CategoryInput, ip string) (*Category, error) {
	if in.Name == nil || *in.Name == "" {
		return nil, ErrNameRequired
	}
	var c Category
	err := s.db.QueryRow(ctx, `
		INSERT INTO categories (name, icon, sort_order)
		VALUES ($1, COALESCE($2, ''), COALESCE($3, 0))
		RETURNING id, name, icon, sort_order, active`,
		*in.Name, in.Icon, in.SortOrder).
		Scan(&c.ID, &c.Name, &c.Icon, &c.SortOrder, &c.Active)
	if err != nil {
		return nil, err
	}
	s.audit(ctx, actorID, "admin.category_create", "category", c.ID, ip)
	return &c, nil
}

func (s *Service) UpdateCategory(ctx context.Context, actorID, id string, in CategoryInput, ip string) (*Category, error) {
	var c Category
	err := s.db.QueryRow(ctx, `
		UPDATE categories SET
			name       = COALESCE($2, name),
			icon       = COALESCE($3, icon),
			sort_order = COALESCE($4, sort_order),
			active     = COALESCE($5, active)
		WHERE id = $1
		RETURNING id, name, icon, sort_order, active`,
		id, in.Name, in.Icon, in.SortOrder, in.Active).
		Scan(&c.ID, &c.Name, &c.Icon, &c.SortOrder, &c.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	s.audit(ctx, actorID, "admin.category_update", "category", id, ip)
	return &c, nil
}

// ErrCategoryInUse **تصنيفٌ عليه متاجر لا يُحذف** — تُنقَل متاجرُه أوّلاً أو يُوقَف.
var ErrCategoryInUse = httpx.NewError(http.StatusConflict, "category_in_use", "errors.category_in_use")

// DeleteCategory **يحذف تصنيفاً لا متجرَ عليه** (قرارُ المالك ٢٠٢٦-١٠-٠٦: «التصنيفات لازم في حذف»).
//
// **ومتجرٌ قائمٌ يحمل تصنيفَه** — فيُردّ `category_in_use` بعدد متاجره. **والمرشَّحُ المعلَّق**
// يفقد تصنيفَه (`NULL`) ولا يمنع الحذف: يختار المكتبُ له تصنيفاً عند التحويل.
func (s *Service) DeleteCategory(ctx context.Context, actorID, id, ip string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var stores int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM merchants WHERE category_id = $1`, id).Scan(&stores); err != nil {
		return err
	}
	if stores > 0 {
		e := *ErrCategoryInUse
		e.Details = map[string]any{"stores": stores}
		return &e
	}
	if _, err := tx.Exec(ctx, `UPDATE merchant_leads SET category_id = NULL WHERE category_id = $1`, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return httpx.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.audit(ctx, actorID, "admin.category_delete", "category", id, ip)
	return nil
}

// ---------- المتاجر ----------

// merchantSelect **دالّةٌ لا ثابت** — لأنّها تبني عدّادَ المخالفات من مصدره
// (`orders.ViolationsCountSQL`) بدل أن تكتبه من جديد، **ورقمُ معامل النافذة
// يختلف باختلاف الاستعلام**: القائمةُ تحمل مرشِّحاتٍ قبله، والمفردُ لا يحمل.
func merchantSelect(daysExpr string) string {
	return `
	SELECT m.id, m.number, m.name, m.description, m.category_id, c.name, c.icon,
	       m.phone, m.address_text, m.owner_user_id, u.phone, NULLIF(u.full_name, ''), sr.phone, sr.invite_code, NULLIF(sr.full_name, ''),
	       ST_Y(m.location::geometry), ST_X(m.location::geometry),
	       lm.path, lm.thumb_path,
	       m.status,
	       -- **بشرط العدّ نفسه** الذي يحظر — لا بشرطٍ يشبهه.
	       --
	       -- وكان هنا عدّادٌ ثانٍ مكتوبٌ بيده: يعدّ الإلغاءَ والرفض **ويُغفل
	       -- الفشلَ بذنب المتجر والإنذاراتِ اليدوية**، ونافذتُه ثلاثون يوماً
	       -- ثابتةً لا الإعداد. **فيرى المالكُ في القائمة «٢» وفي الملفّ «٤»**
	       -- ولا يعرف أيّهما يُصدّق ولا أيّهما يحظر.
	       --
	       -- والتعليقُ القديم كان يقول «بشرط العدّ نفسه لا بشرطٍ يشبهه» —
	       -- **والوصفُ صحيحٌ والتنفيذُ خالفه.** فصار الشرطُ يأتي من مصدره.
	       ` + orders.ViolationsCountSQL("m.id", daysExpr) + `,
	       m.commission_percent, m.emergency_closed, m.accepts_returns, m.created_at,
	       -- **ومنطقتُه — معرّفاً للنموذج ونصّاً للقراءة.**
	       --
	       -- **والنصُّ يُبنى ولا يُخزَّن**: اسمٌ منسوخٌ في صفٍّ يشيخ حين
	       -- يُعدَّل في مصدره، **فيبقى في اللوحة اسمٌ بدّله المالكُ من سنة.**
	       m.district_id::text,
	       COALESCE(dd.name || '، ' || gg.name, ''),
	       m.settlement_method, m.featured, m.featured_order, m.uses_ameen, m.wa_items_enabled, m.price_may_change
	FROM merchants m
	JOIN categories c ON c.id = m.category_id
	LEFT JOIN users u ON u.id = m.owner_user_id
	LEFT JOIN users sr ON sr.id = m.sales_rep_user_id
	LEFT JOIN media lm ON lm.id = m.logo_media_id
	LEFT JOIN districts dd ON dd.id = m.district_id
	LEFT JOIN governorates gg ON gg.id = dd.governorate_id`
}

// MerchantNumberMatchSQL **شرطُ «هذا النصُّ رقمُ هذا المتجر»** — مركزيٌّ لا منسوخ.
//
// **يقبل ما يكتبه الموظّف كما يراه**: «#M-1045» و«M-1045» و«m1045» و«1045».
// **والمطابقةُ تامّةٌ لا جزئيّة** — «104» لا يجد ١٠٤٥، **وإلّا صار البحثُ برقمٍ
// قصيرٍ يُرجع نصفَ المتاجر.**
func MerchantNumberMatchSQL(alias, param string) string {
	return alias + `.number::text = regexp_replace(btrim(` + param + `), '^#?[Mm]-?', '')`
}

// MerchantLabelSQL **«الاسم #M-1045» نصّاً واحداً** — لتحذيرٍ يعرض أسماءً مجموعةً
// في سطر (مرشَّحٌ باسم متجرٍ قائم)، **فيُعرف أيُّ «القصور» هو.**
//
// **والرقمُ معزولُ الاتّجاه** (`U+2066`…`U+2069`): «#M-» لاتينيٌّ داخل سطرٍ عربيّ،
// **وبلا عزلٍ تقفز علامةُ «#» إلى الطرف الآخر.** وهو شكلُ `fmtStoreNo` في الويب نفسُه.
func MerchantLabelSQL(alias string) string {
	return alias + `.name || ' ' || chr(8294) || '#M-' || ` + alias + `.number::text || chr(8297)`
}

// banDays نافذةُ عدّ المخالفات — **من الإعداد لا من رقمٍ ثابت.**
//
// **وثلاثون عند الجهل** كما في المحرّك، فلا يختلف عرضٌ عن قرار.
func (s *Service) banDays(ctx context.Context) int64 {
	if s.settings != nil {
		if v := s.settings.GetInt(ctx, "merchants.cancel_ban_days"); v > 0 {
			return v
		}
	}
	return 30
}

func scanMerchant(row pgx.Row) (*Merchant, error) {
	var m Merchant
	err := row.Scan(&m.ID, &m.Number, &m.Name, &m.Description, &m.CategoryID, &m.CategoryName, &m.CategoryIcon,
		&m.Phone, &m.AddressText, &m.OwnerUserID, &m.OwnerPhone, &m.OwnerName, &m.SalesRepPhone, &m.SalesRepCode, &m.SalesRepName,
		&m.Lat, &m.Lng, &m.LogoURL, &m.LogoThumbURL,
		&m.Status, &m.Violations, &m.CommissionExact, &m.EmergencyClosed, &m.AcceptsReturns, &m.CreatedAt, &m.DistrictID, &m.District,
		&m.SettlementMethod, &m.Featured, &m.FeaturedOrder, &m.UsesAmeen, &m.WaItemsEnabled, &m.PriceMayChange)
	if err != nil {
		return nil, err
	}
	m.LogoURL = media.URLForPtr(m.LogoURL)
	m.LogoThumbURL = media.URLForPtr(m.LogoThumbURL)
	m.CommissionPct = pricing.RoundedPtr(m.CommissionExact)
	return &m, nil
}

// ListMerchants متاجرُ المنصة بمرشِّحاتها.
//
// **و`repID` يجعلها تصلح لملفّ المندوب**: «أيُّ متاجرَ جلبها هذا؟» سؤالٌ يُسأل
// في ملفّه لا في قائمةٍ عامّةٍ تُبحث بالاسم. **ونقطةٌ ثانيةٌ تُبنى لأجله كانت
// ستُكرّر الاستعلامَ نفسَه بشرطٍ واحدٍ زائد** — وهي عائلةُ «قاعدةٌ مكتوبةٌ
// مرّتين» التي أتعبتنا.
func (s *Service) ListMerchants(ctx context.Context, query, categoryID, status, repID, ownerID string, page, perPage int) (*MerchantPage, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	// ══════════════════════════════════════════════════════════════════
	// **ومالكُه مُرشِّحٌ كسائره**
	// ══════════════════════════════════════════════════════════════════
	//
	// (كشفه فحصُ المالك ٢٠٢٦-٠٨-١٦.)
	//
	// **كان الشرطُ يعرف الاسمَ والتصنيفَ والحالَ والمندوبَ ولا يعرف المالك**
	// — **وتبويبُ «متاجره» في ملفّ صاحب المتجر ينادي بلا شرطٍ أصلاً**،
	// فيعرض **متاجرَ المنصّة كلَّها** تحت عنوان «متاجرُ يملكها».
	//
	// **ولم يُرَ**: في القاعدة متجرٌ واحد، **فبدا صحيحاً.** وحين تصير
	// عشرين **يرى كلُّ صاحبِ متجرٍ متاجرَ العشرين في ملفّه** — والنظرةُ
	// العامّةُ فوقَه تقول الصحيح، **فرقمان متناقضان في صفحةٍ واحدة.**
	// **وبرقمه أيضاً** — «M-1045» أو «1045» يجد متجرَه (طلبُ المالك ٢٠٢٦-١٠-١٦).
	where := ` WHERE ($1 = '' OR m.name ILIKE '%'||$1||'%' OR m.phone ILIKE '%'||$1||'%'
	                  OR ` + MerchantNumberMatchSQL("m", "$1") + `)
	           AND ($2 = '' OR m.category_id::text = $2)
	           AND ($3 = '' OR m.status = $3)
	           AND ($4 = '' OR m.sales_rep_user_id::text = $4)
	           AND ($5 = '' OR m.owner_user_id::text = $5)`

	var total int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM merchants m`+where,
		query, categoryID, status, repID, ownerID).Scan(&total); err != nil {
		return nil, err
	}

	rows, err := s.db.Query(ctx, merchantSelect("$6")+where+`
		ORDER BY m.created_at DESC LIMIT $7 OFFSET $8`,
		query, categoryID, status, repID, ownerID, s.banDays(ctx), perPage, (page-1)*perPage)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	merchants := []Merchant{}
	for rows.Next() {
		m, err := scanMerchant(rows)
		if err != nil {
			return nil, err
		}
		merchants = append(merchants, *m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &MerchantPage{Merchants: merchants, Total: total, Page: page, PerPage: perPage}, nil
}

type MerchantInput struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	CategoryID  *string `json:"category_id"`
	Phone       *string `json:"phone"`
	AddressText *string `json:"address_text"`
	Status      *string `json:"status"`
	// CommissionPct تجاوزُ عمولة هذا المتجر — **وسالبُ الواحدِ يمحوه**
	// فيعود إلى `merchants.commission_value` العامّ.
	//
	// **وبمنزلتين** (`1.5`، قرارُ المالك ٢٠٢٦-١٠-١٨) — و`1.555` تُردّ عند الفكّ.
	CommissionPct   *pricing.Percent2 `json:"commission_percent"`
	EmergencyClosed *bool             `json:"emergency_closed"`
	// AcceptsReturns أيستردّ هذا المتجرُ بضاعةَ طلبٍ تعذّر تسليمُه.
	//
	// **بندٌ في الاتّفاق معه لا رأيٌ يُبديه ساعتَها** — وعليه يظهر زرُّ «رُدّت
	// إلى المتجر» في شاشة العمليات. **ومن يملك تغييرَه وحدَه يغلقه ساعةَ تُردّ
	// إليه بضاعة**، ولذلك موضعُه بطاقةُ المتجر عند الإدارة (قرارُ المالك
	// ٢٠٢٦-٠٨-٠٤).
	AcceptsReturns *bool `json:"accepts_returns"`
	// UsesAmeen هل لدى المتجر برنامج الأمين (ترحيل 0514).
	UsesAmeen *bool `json:"uses_ameen"`
	// WaItemsEnabled مفتاح بوت أصناف الواتساب لهذا المتجر (0531). NULL لا يمسّ.
	WaItemsEnabled *bool `json:"wa_items_enabled"`
	// PriceMayChange «أسعاره ممكن تتغيّر» — NULL لا يمسّ (للإدارة).
	PriceMayChange *bool `json:"price_may_change"`
	// OwnerPhone **صاحبُ المتجر — ولا متجرَ بلاه.**
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٥: «فتحُ متجرٍ بدون صاحبِ متجرٍ غلطٌ كبير
	//  — المفروض أن يكون الاثنان مرتبطين».)
	//
	// **ومتجرٌ بلا صاحبٍ لا يفتح بوّابتَه أحد**: لا يقبل طلباً ولا
	// يحضّره، **وطلبٌ يُسنَد إليه يقف** — ولا يظهر في أيّ شاشةٍ أنّ
	// السببَ حسابٌ ناقص.
	//
	// **والعكسُ ممنوعٌ من قبل** (`checkGrantable`): دورُ التاجر لا
	// يُمنح بيدٍ — **فلا تاجرَ بلا متجرٍ ولا متجرَ بلا تاجر.**
	OwnerPhone *string `json:"owner_phone"`
	// OwnerPassword **كلمةُ مرورٍ مؤقّتةٌ لحسابه الجديد.**
	//
	// **ولا تُلمس كلمةُ حسابٍ قائم** — ومن كان في المنصّة يدخل
	// بكلمته التي يعرفها.
	OwnerPassword *string `json:"owner_password"`
	// OwnerName **اسمُه** — يُكتب في حسابه إن كان جديدا.
	//
	// **وكان يُنشأ باسمٍ فارغ**: فيصير في الحسابات صفٌّ برقمٍ بلا اسم،
	// **ولا يُعرف من هو حتّى يُفتح متجرُه.**
	OwnerName    *string `json:"owner_name"`
	SalesRepCode *string `json:"sales_rep_code"` // كود دعوة المندوب — يُنسب له المتجر
	// DistrictID **منطقةُ المتجر الإداريّة.**
	//
	// (سؤالُ المالك ٢٠٢٦-٠٨-٣٠: «عند إنشاء متجرٍ جديد يجب أن نختار
	//  المحافظة والمنطقة، ليُربط المتجرُ بمحافظةٍ ومنطقة».)
	//
	// **وهو المسارُ الثالث**: نموذجُ الويب وتطبيقُ المندوب يرسلانها في
	// طلب الانضمام، **والأدمنُ يُنشئ المتجرَ مباشرةً من لوحته** — فكان
	// يُولد بلا منطقةٍ ولا يُصفّى ولا يُقرأ عنوانُه كاملاً.
	//
	// **وبابٌ من ثلاثةٍ يُترك مفتوحاً يُبطل إغلاقَ الاثنين.**
	//
	// **و`NULL` تعني «لا تمسّها» في التعديل** — كما كلُّ حقلٍ هنا.
	DistrictID *string  `json:"district_id"`
	Lat        *float64 `json:"lat"` // دبوس الموقع على الخريطة
	Lng        *float64 `json:"lng"`
	// معرف وسائط الشعار: غير مُرسل = بلا تغيير، "" = إزالة الشعار
	LogoMediaID *string `json:"logo_media_id"`
	// TransferReason **سببُ نقلِ المتجر من مندوبٍ إلى آخر — إلزاميٌّ عند النقل.**
	//
	// **ونقلُ `sales_rep_user_id` يحوّل ملكيّةَ العمولة المستقبليّة ونسبةَ الهدف**
	// (يقرأ `settleRep` المندوبَ الحاليَّ لحظةَ التسليم) — **ففعلٌ ماليٌّ صامتٌ
	// بلا سببٍ لا يُراجَع ولا يُنازَع فيه.** يُطلب فقط حين يختلف المندوبُ الجديد
	// عن القديم؛ وتبديلُ اسمٍ أو هاتفٍ لا يلزمه.
	TransferReason *string `json:"transfer_reason"`
	// Featured و`FeaturedOrder` **«متجر مميّز» وترتيبُه في شريط السوق** (٢٠٢٦-١٠-١٨).
	//
	// **و`NULL` لا تمسّ** كسائر الحقول — وتبديلُهما يُقيَّد بحدثٍ مستقلٍّ بالقيمتين.
	Featured      *bool `json:"featured"`
	FeaturedOrder *int  `json:"featured_order"`
}

// requirePoint **يتحقّق أنّ الدبّوس موجودٌ وفي حدود الأرض.**
//
// **والصفرُ نقطةٌ صالحةٌ في البحر قرب غانا** — فلا يُقبل ضمناً على أنّه
// «فارغ»: من أرسل `0,0` أرسل موضعاً، **وهو ليس موضعَ متجرٍ في الرقّة.**
func requirePoint(lat, lng *float64) error {
	if lat == nil || lng == nil {
		return ErrLocationRequired
	}
	if *lat < -90 || *lat > 90 || *lng < -180 || *lng > 180 {
		return ErrLocationRequired
	}
	if *lat == 0 && *lng == 0 {
		return ErrLocationRequired
	}
	return nil
}

// CreateMerchantTx كـ`CreateMerchant` **في معاملةٍ مُمرَّرة**.
//
// **وُجدت لأجل تحويل المرشَّح** (`PF-01`): **كان يُنشأ المتجرُ ثمّ
// تُدفَع المكافأةُ ثمّ يُثبَّت التحويل، كلٌّ في عمليّةٍ على حدة.**
// **فسقوطُ الأخيرة يترك متجراً ومكافأةً ومرشَّحاً ما يزال `new`** —
// **والإعادةُ تُنشئ متجراً ثانياً.**
//
// **والتدقيقُ خارجَ المعاملة**: أفضلُ جهدٍ بقرارٍ قائم (`PF-06`)،
// **وسقوطُه لا يُسقط إنشاءَ متجرٍ صحيح.**
func (s *Service) CreateMerchantTx(ctx context.Context, q dbtx.Querier,
	actorID string, in MerchantInput, ip string) (string, error) {
	if in.Name == nil || *in.Name == "" || in.CategoryID == nil {
		return "", ErrNameRequired
	}
	if err := validCommission(in.CommissionPct, false); err != nil {
		return "", err
	}
	if err := requirePoint(in.Lat, in.Lng); err != nil {
		return "", err
	}
	if in.OwnerPhone == nil || strings.TrimSpace(*in.OwnerPhone) == "" {
		return "", ErrOwnerRequired
	}
	name := ""
	if in.OwnerName != nil {
		name = strings.TrimSpace(*in.OwnerName)
	}
	pass := ""
	if in.OwnerPassword != nil {
		pass = *in.OwnerPassword
	}
	ownerID, err := s.identity.EnsureUserWithRoleTx(ctx, q, actorID,
		*in.OwnerPhone, "merchant", name, pass)
	if err != nil {
		return "", err
	}
	// **والاسمُ يُحفظ ولو كان صاحبُ المتجر حساباً قائماً** (٢٠٢٦-١٠-٢٠).
	if name != "" {
		if _, err := q.Exec(ctx, `UPDATE users SET full_name = $2, updated_at = now()
			WHERE id = $1 AND full_name IS DISTINCT FROM $2`, ownerID, name); err != nil {
			return "", err
		}
	}
	var repID *string
	if in.SalesRepCode != nil && *in.SalesRepCode != "" {
		user, err := s.identity.SalesRepByInviteCode(ctx, *in.SalesRepCode)
		if err != nil {
			return "", err
		}
		repID = &user.ID
	}

	var id string
	err = q.QueryRow(ctx, `
		INSERT INTO merchants (name, description, category_id, phone, address_text, owner_user_id, sales_rep_user_id, location, city_id, logo_media_id, commission_percent, default_prep_minutes, district_id)
		VALUES ($1, COALESCE($2,''), $3, COALESCE($4,''), COALESCE($5,''), $6, $7,
		        CASE WHEN $8::float8 IS NOT NULL AND $9::float8 IS NOT NULL
		             THEN ST_SetSRID(ST_MakePoint($9::float8, $8::float8), 4326)::geography END,

		        -- ══════════════════════════════════════════════════════
		        -- **والمدينةُ تُشتقّ من الموقع — لا تُترك فارغة**
		        -- ══════════════════════════════════════════════════════
		        --
		        -- (شكوى المالك ٢٠٢٦-٠٨-٢٢: «الأصنافُ لم تظهر بالتطبيق
		        --  أبداً».)
		        --
		        -- **كان العمودُ لا يُذكر هنا إطلاقاً** — فكلُّ متجرٍ
		        -- يُولد بلا مدينة. **وترشيحُ السوق يشترط أن تساوي
		        -- مدينةُ المتجر مدينةَ الزبون** (city_filter.go:87)،
		        -- **فلا يظهر المتجرُ لأحدٍ أبداً.**
		        --
		        -- **والأثرُ صامتٌ تماماً**: الأقسامُ تُعرض والعدّادُ صفر،
		        -- ولا خطأَ ولا سجلّ. **وقِيس على الإنتاج**: ٣٧٦ صنفاً
		        -- في القاعدة، **وصفرٌ لمن يرسل موقعَه.**
		        --
		        -- **وتُشتقّ ولا تُسأل**: صاحبُ المتجر يضع نقطتَه على
		        -- الخريطة، **والمدينةُ تُعرف منها** — وسؤالُه عنها بعد
		        -- ذلك سؤالٌ عمّا قاله.
		        -- **والتعبيرُ مركزيٌّ لا منسوخ** (٢٠٢٦-٠٩-١٧): **كان
		        -- مكتوباً هنا بيدٍ وفي التحديث بأخرى** — **ونسختان
		        -- بمعنىً واحدٍ تفترقان يومَ يتبدّل أحدُهما وحدَه.**
		        `+CityOfPointSQL(8, 9)+`,
		        NULLIF(COALESCE($10, ''), '')::uuid,
		        -- **ولا يُنسخ الافتراضُ في العمود.**
		        --
		        -- كان يُقرأ المفتاحُ هنا بـCOALESCE — فيولد كلُّ متجرٍ برقمٍ
		        -- خاصٍّ به يساوي العامَّ يومَ وُلد، **ثمّ لا يتحرّك حين يتحرّك
		        -- العامّ.** والفراغُ الآن يعني «اتبع العامّ» فعلاً.
		        $11,

		        -- وقت التحضير الافتراضي من اللوحة لا من افتراض العمود: كان ٢٠
		        -- مكتوباً في الترحيل 0035، يرثه كل متجرٍ جديد ولا يملك المالك
		        -- تغييره لمن يأتي بعده.
		        -- **ومن المخزن لا برقمٍ مكتوبٍ هنا** — الافتراضُ في الفهرس وحدَه.
		        $12,

		        -- **ومنطقتُه الإداريّة** — يختارها منشئُ المتجر.
		        --
		        -- **ولا تُشتقّ من المدينة**: المدينةُ تُشتقّ من النقطة
		        -- (أعلاه), **والمنطقةُ اختيارُ إنسانٍ يعرف أين هو.**
		        NULLIF(COALESCE($13, ''), '')::uuid)
		RETURNING id`,
		*in.Name, in.Description, *in.CategoryID, in.Phone, in.AddressText, ownerID,
		repID, in.Lat, in.Lng, in.LogoMediaID, in.CommissionPct,
		s.settings.GetInt(ctx, "merchants.default_prep_minutes"),
		in.DistrictID).Scan(&id)
	if isFKViolation(err) {
		return "", ErrCategoryInvalid
	}
	if err != nil {
		return "", err
	}
	s.audit(ctx, actorID, "admin.merchant_create", "merchant", id, ip)
	return id, nil
}

func (s *Service) CreateMerchant(ctx context.Context, actorID string, in MerchantInput, ip string) (*Merchant, error) {
	if in.Name == nil || *in.Name == "" || in.CategoryID == nil {
		return nil, ErrNameRequired
	}
	if err := validCommission(in.CommissionPct, false); err != nil {
		return nil, err
	}
	// **ويُفحص هنا لا في الواجهة** — الإنشاءُ يقع من لوحة الإدارة ومن
	// شاشة المندوب معاً، **وحارسٌ في واجهةٍ واحدةٍ يُلتفّ عليه من
	// الأخرى.**
	if err := requirePoint(in.Lat, in.Lng); err != nil {
		return nil, err
	}
	// **ولا متجرَ بلا صاحب** — (قرارُ المالك ٢٠٢٦-٠٨-١٥).
	if in.OwnerPhone == nil || strings.TrimSpace(*in.OwnerPhone) == "" {
		return nil, ErrOwnerRequired
	}
	ownerID, err := s.resolveOwner(ctx, actorID, in.OwnerPhone, in.OwnerName, in.OwnerPassword, ip)
	if err != nil {
		return nil, err
	}
	repID, err := s.resolveRep(ctx, in.SalesRepCode)
	if err != nil {
		return nil, err
	}

	var id string
	err = s.db.QueryRow(ctx, `
		INSERT INTO merchants (name, description, category_id, phone, address_text, owner_user_id, sales_rep_user_id, location, city_id, logo_media_id, commission_percent, default_prep_minutes, district_id)
		VALUES ($1, COALESCE($2,''), $3, COALESCE($4,''), COALESCE($5,''), $6, $7,
		        CASE WHEN $8::float8 IS NOT NULL AND $9::float8 IS NOT NULL
		             THEN ST_SetSRID(ST_MakePoint($9::float8, $8::float8), 4326)::geography END,

		        -- ══════════════════════════════════════════════════════
		        -- **والمدينةُ تُشتقّ من الموقع — لا تُترك فارغة**
		        -- ══════════════════════════════════════════════════════
		        --
		        -- (شكوى المالك ٢٠٢٦-٠٨-٢٢: «الأصنافُ لم تظهر بالتطبيق
		        --  أبداً».)
		        --
		        -- **كان العمودُ لا يُذكر هنا إطلاقاً** — فكلُّ متجرٍ
		        -- يُولد بلا مدينة. **وترشيحُ السوق يشترط أن تساوي
		        -- مدينةُ المتجر مدينةَ الزبون** (city_filter.go:87)،
		        -- **فلا يظهر المتجرُ لأحدٍ أبداً.**
		        --
		        -- **والأثرُ صامتٌ تماماً**: الأقسامُ تُعرض والعدّادُ صفر،
		        -- ولا خطأَ ولا سجلّ. **وقِيس على الإنتاج**: ٣٧٦ صنفاً
		        -- في القاعدة، **وصفرٌ لمن يرسل موقعَه.**
		        --
		        -- **وتُشتقّ ولا تُسأل**: صاحبُ المتجر يضع نقطتَه على
		        -- الخريطة، **والمدينةُ تُعرف منها** — وسؤالُه عنها بعد
		        -- ذلك سؤالٌ عمّا قاله.
		        -- **والتعبيرُ مركزيٌّ لا منسوخ** (٢٠٢٦-٠٩-١٧): **كان
		        -- مكتوباً هنا بيدٍ وفي التحديث بأخرى** — **ونسختان
		        -- بمعنىً واحدٍ تفترقان يومَ يتبدّل أحدُهما وحدَه.**
		        `+CityOfPointSQL(8, 9)+`,
		        NULLIF(COALESCE($10, ''), '')::uuid,
		        -- **ولا يُنسخ الافتراضُ في العمود.**
		        --
		        -- كان يُقرأ المفتاحُ هنا بـCOALESCE — فيولد كلُّ متجرٍ برقمٍ
		        -- خاصٍّ به يساوي العامَّ يومَ وُلد، **ثمّ لا يتحرّك حين يتحرّك
		        -- العامّ.** والفراغُ الآن يعني «اتبع العامّ» فعلاً.
		        $11,

		        -- وقت التحضير الافتراضي من اللوحة لا من افتراض العمود: كان ٢٠
		        -- مكتوباً في الترحيل 0035، يرثه كل متجرٍ جديد ولا يملك المالك
		        -- تغييره لمن يأتي بعده.
		        -- **ومن المخزن لا برقمٍ مكتوبٍ هنا** — الافتراضُ في الفهرس وحدَه.
		        $12,

		        -- **ومنطقتُه الإداريّة** — يختارها منشئُ المتجر.
		        --
		        -- **ولا تُشتقّ من المدينة**: المدينةُ تُشتقّ من النقطة
		        -- (أعلاه), **والمنطقةُ اختيارُ إنسانٍ يعرف أين هو.**
		        NULLIF(COALESCE($13, ''), '')::uuid)
		RETURNING id`,
		*in.Name, in.Description, *in.CategoryID, in.Phone, in.AddressText, ownerID,
		repID, in.Lat, in.Lng, in.LogoMediaID, in.CommissionPct,
		s.settings.GetInt(ctx, "merchants.default_prep_minutes"),
		in.DistrictID).Scan(&id)
	if isFKViolation(err) {
		return nil, ErrCategoryInvalid
	}
	if err != nil {
		return nil, err
	}
	s.audit(ctx, actorID, "admin.merchant_create", "merchant", id, ip)
	return s.merchantByID(ctx, id)
}

// ErrMerchantBanLocked **متجرٌ محظورٌ لا يُفتح ولا يُغلق من هنا** — بابُ الحظر وحدَه.
var ErrMerchantBanLocked = httpx.NewError(http.StatusConflict,
	"merchant_ban_locked", "errors.merchant_ban_locked")

func (s *Service) UpdateMerchant(ctx context.Context, actorID, id string, in MerchantInput, ip string) (*Merchant, error) {
	return s.updateMerchant(ctx, actorID, id, in, ip, CommissionByAdmin)
}

// CommissionByAdmin و CommissionByRep **من غيّر نسبةَ عمولة المتجر** — يُكتبان في حدث
// `merchant.commission_change` ليُعرف أهو المكتب أم المندوب (قرارُ المالك ٢٠٢٦-١١-٠٤).
const (
	CommissionByAdmin = "admin"
	CommissionByRep   = "rep"
)

// SetMerchantCommissionByRep **المندوبُ يضبط نسبةَ عمولة متجر عميله** (قرارُ المالك ٢٠٢٦-١١-٠٤:
// «بين ال0 وال10 بالمية»، فوراً بلا موافقة المكتب). **الطريقُ نفسُه الذي يكتب به الأدمن**
// (`updateMerchant`) فلا تفترق الكتابتان، والحدودُ يفحصها الخادمُ من الإعدادات قبله.
//
// **والطلبُ المفتوحُ يُسوّى بالنسبة الحاليّة، والمسلَّمُ لا يُمسّ** — كتعديل الأدمن تماماً (قرارُ
// المالك ٢٠٢٦-١١-٠٤، الخيار الأوّل). **والتسويةُ عند الاستلام من المتجر**: فيُسوّى بها كلُّ طلبٍ
// لم يُستلم بعد، **والمستلَمُ يبقى على نسبة استلامه** (`merchant_settlements.commission_percent`،
// الهجرة 0506، خلل PD-1).
func (s *Service) SetMerchantCommissionByRep(ctx context.Context, repID, id string, pct pricing.Percent2, ip string) (*Merchant, error) {
	return s.updateMerchant(ctx, repID, id, MerchantInput{CommissionPct: &pct}, ip, CommissionByRep)
}

func (s *Service) updateMerchant(ctx context.Context, actorID, id string, in MerchantInput, ip, by string) (*Merchant, error) {
	if err := validCommission(in.CommissionPct, true); err != nil {
		return nil, err
	}
	// **ونسبتُه قبل التعديل** — ليُقيَّد التبديلُ بقيمتيه (قرارُ المالك ٢٠٢٦-١١-٠٤).
	var oldCommission *pricing.Percent2
	if in.CommissionPct != nil {
		if err := s.db.QueryRow(ctx,
			`SELECT commission_percent FROM merchants WHERE id = $1`, id).Scan(&oldCommission); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, httpx.ErrNotFound
			}
			return nil, err
		}
	}
	// **ترتيبُ الشريط من صفرٍ إلى ١٠٠٠٠** — والسالبُ خطأُ كتابةٍ لا ترتيب.
	if in.FeaturedOrder != nil && (*in.FeaturedOrder < 0 || *in.FeaturedOrder > 10000) {
		return nil, ErrBadFeaturedOrder
	}
	// `suspended` تُقبل هنا للأدمن، ولها نقطتُها الخاصّة (merchant_violations.go)
	// التي تُسجّل السبب. **وقبولُها هنا يمنع حالةً لا تُرفع إلا بجراحةٍ في
	// القاعدة** لو أُغفلت.
	// **و`prize` متجرُ «جوائز رحّال غو»** (قرارُ المالك ٢٠٢٦-١١-٢٣) — مخفيٌّ عن السوق كلِّه،
	// وأصنافُه في صفحة الجوائز وحدَها. **وواحدٌ لا غير** (`merchants_one_prize_store`).
	if in.Status != nil && *in.Status != "active" && *in.Status != "inactive" &&
		*in.Status != "suspended" && *in.Status != "prize" {
		return nil, ErrNameRequired
	}
	// ══════════════════════════════════════════════════════════════════
	// **و«فتح» لا يرفع حظراً أبداً** (قرارُ المالك ٢٠٢٦-١٠-٠٤)
	// ══════════════════════════════════════════════════════════════════
	//
	// **كان زرُّ «فتح» يبعث `active` فيرفع الحظرَ من الباب الخلفيّ** — بلا سببٍ ولا
	// قيدِ «رفع حظر» وبصلاحية «إدارة المتاجر» لا «السلامة». **فالحالُ من هنا لا
	// تُمسّ ما دام المتجرُ محظوراً، ولا يُحظر من هنا**: بابُهما `/suspend` بسببٍ وإشعار.
	if in.Status != nil {
		if *in.Status == "suspended" {
			return nil, ErrMerchantBanLocked
		}
		var cur string
		if err := s.db.QueryRow(ctx, `SELECT status FROM merchants WHERE id = $1`, id).Scan(&cur); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, httpx.ErrNotFound
			}
			return nil, err
		}
		if cur == "suspended" {
			return nil, ErrMerchantBanLocked
		}
	}
	ownerID, err := s.resolveOwner(ctx, actorID, in.OwnerPhone, in.OwnerName, in.OwnerPassword, ip)
	if err != nil {
		return nil, err
	}
	repID, err := s.resolveRep(ctx, in.SalesRepCode)
	if err != nil {
		return nil, err
	}

	// ══════════════════════════════════════════════════════════════════
	// **ونقلُ المتجر بين مندوبَين يُوثَّق بسببٍ إلزاميّ** (RQ-transfer)
	// ══════════════════════════════════════════════════════════════════
	//
	// **نقلُ `sales_rep_user_id` يحوّل عمولةَ كلّ طلبٍ قادمٍ ونسبةَ الهدف** —
	// يقرأ `settleRep` المندوبَ الحاليَّ لحظةَ التسليم، ويَعُدّ الهدفُ المتاجرَ
	// بمندوبها الحاليّ. **ففعلٌ ماليٌّ صامتٌ لا يُراجَع.** يُقرأ القديمُ قبل
	// الكتابة؛ فإن اختلف عنه الجديدُ فهو نقلٌ يلزمه سبب، ويُكتب له حدثُ تدقيقٍ
	// مستقلٌّ بالمصدر والوجهة والفاعل والسبب. **وتبديلُ اسمٍ أو هاتفٍ لا يلزمه.**
	var fromRep *string
	transfer := false
	if repID != nil {
		if err := s.db.QueryRow(ctx,
			`SELECT sales_rep_user_id::text FROM merchants WHERE id = $1`, id).Scan(&fromRep); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, httpx.ErrNotFound
			}
			return nil, err
		}
		if fromRep == nil || *fromRep != *repID {
			transfer = true
			if in.TransferReason == nil || strings.TrimSpace(*in.TransferReason) == "" {
				return nil, ErrTransferReasonRequired
			}
		}
	}

	// **وحالُ «المميّز» قبل التعديل** — ليُقيَّد التبديلُ بقيمتيه.
	var wasFeatured bool
	var wasOrder int
	featuredTouched := in.Featured != nil || in.FeaturedOrder != nil
	if featuredTouched {
		if err := s.db.QueryRow(ctx,
			`SELECT featured, featured_order FROM merchants WHERE id = $1`, id).Scan(&wasFeatured, &wasOrder); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, httpx.ErrNotFound
			}
			return nil, err
		}
	}

	tag, err := s.db.Exec(ctx, `
		UPDATE merchants SET
			name          = COALESCE($2, name),
			description   = COALESCE($3, description),
			category_id   = COALESCE($4, category_id),
			phone         = COALESCE($5, phone),
			address_text  = COALESCE($6, address_text),
			status        = COALESCE($7, status),
			-- **وسالبُ الواحدِ يمحو التجاوز.**
			--
			-- COALESCE وحدَه لا يفرّق بين «لم يُرسَل» و«أُرسل فارغاً» — وكلاهما
			-- NULL. **فمن أراد أن يعيد متجراً إلى العمولة العامّة لم يملك
			-- سبيلاً**: كلُّ إرسالٍ يُقرأ «بلا تغيير»، فيبقى رقمُه القديم
			-- يحكمه **بينما يظنّ المالكُ أنّ المفتاحَ العامَّ يحكمه.**
			commission_percent = CASE WHEN $13::numeric IS NULL THEN commission_percent
			                          WHEN $13::numeric < 0 THEN NULL
			                          ELSE $13::numeric END,
			emergency_closed = COALESCE($8, emergency_closed),
			accepts_returns = COALESCE($15, accepts_returns),
			-- **واختيارُ الاسترداد من اللوحة تأكيدٌ بعد سؤال المتجر** (٢٠٢٦-١٠-٠٨).
			returns_confirmed_at = CASE WHEN $15::bool IS NULL THEN returns_confirmed_at ELSE now() END,
			returns_confirmed_by = CASE WHEN $15::bool IS NULL THEN returns_confirmed_by ELSE 'admin' END,
			owner_user_id = COALESCE($9, owner_user_id),
			sales_rep_user_id = COALESCE($10, sales_rep_user_id),
			location      = COALESCE(
				CASE WHEN $11::float8 IS NOT NULL AND $12::float8 IS NOT NULL
				     THEN ST_SetSRID(ST_MakePoint($12::float8, $11::float8), 4326)::geography END,
				location),
			-- ══════════════════════════════════════════════════════
			-- **والمدينةُ تُعاد مع الموقع — وإلّا شاخت** (٢٠٢٦-٠٩-١٦)
			-- ══════════════════════════════════════════════════════
			--
			-- **وكان الموقعُ يُبدَّل والمدينةُ تبقى** — **فمتجرٌ انتقل
			-- يظلّ منسوباً إلى مدينته الأولى**: **يراه من لا يصله،
			-- ولا يراه من يجاوره.**
			--
			-- **ولا تُمحى حين لا نقطةَ تُرسَل**: تبديلُ الاسمِ وحدَه لا
			-- يُنسي المتجرَ مدينتَه.
			city_id       = CASE
				WHEN $11::float8 IS NOT NULL AND $12::float8 IS NOT NULL
				THEN `+CityOfPointSQL(11, 12)+`
				ELSE city_id END,
			logo_media_id = CASE WHEN $14::text IS NULL THEN logo_media_id
			                     ELSE NULLIF($14, '')::uuid END,
			-- **والمنطقةُ تُبدَّل حين تُرسَل وحدَها.**
			--
			-- **وهي بابُ إصلاحِ ما وُلد بلا منطقة** — ومتاجرُ اليومَ نُسبت
			-- بالترحيل، **وما يُنشأ غداً من مسارٍ ثالثٍ لم يُغلق يُصلَح
			-- من هنا.**
			district_id   = CASE WHEN $16::text IS NULL THEN district_id
			                     ELSE NULLIF($16, '')::uuid END,
			-- **«متجر مميّز» وترتيبُه** (٢٠٢٦-١٠-١٨) — لا يُمسّان حين لا يُرسَلان.
			featured       = COALESCE($17, featured),
			featured_order = COALESCE($18, featured_order),
			uses_ameen     = COALESCE($19, uses_ameen),
			wa_items_enabled = COALESCE($20, wa_items_enabled),
			price_may_change = COALESCE($21, price_may_change),
			updated_at    = now()
		WHERE id = $1`,
		id, in.Name, in.Description, in.CategoryID, in.Phone, in.AddressText, in.Status, in.EmergencyClosed, ownerID, repID, in.Lat, in.Lng, in.CommissionPct, in.LogoMediaID, in.AcceptsReturns, in.DistrictID, in.Featured, in.FeaturedOrder, in.UsesAmeen, in.WaItemsEnabled, in.PriceMayChange)
	if isFKViolation(err) {
		return nil, ErrCategoryInvalid
	}
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, httpx.ErrNotFound
	}
	if by == CommissionByAdmin {
		s.audit(ctx, actorID, "admin.merchant_update", "merchant", id, ip)
	}
	// **وتبديلُ «أسعاره ممكن تتغيّر» حدثٌ مستقلٌّ بقيمته** (قرار المالك ٢٠٢٦-١٢-٠٦).
	if in.PriceMayChange != nil {
		s.auditDetail(ctx, actorID, "admin.merchant_price_notice", "merchant", id, ip,
			map[string]any{"merchant_id": id, "price_may_change": *in.PriceMayChange})
	}
	if in.CommissionPct != nil {
		var newCommission *pricing.Percent2
		if *in.CommissionPct >= 0 {
			v := *in.CommissionPct
			newCommission = &v
		}
		s.auditCommissionChange(ctx, actorID, id, ip, by, oldCommission, newCommission)
	}
	// **وتبديلُ «متجر مميّز» أو ترتيبِه حدثٌ مستقلٌّ بالقيمتين** — من أظهر متجراً
	// في رأس السوق ومتى سؤالٌ يُسأل بعد شهر.
	if featuredTouched {
		nowFeatured, nowOrder := wasFeatured, wasOrder
		if in.Featured != nil {
			nowFeatured = *in.Featured
		}
		if in.FeaturedOrder != nil {
			nowOrder = *in.FeaturedOrder
		}
		if nowFeatured != wasFeatured || nowOrder != wasOrder {
			s.auditDetail(ctx, actorID, "admin.merchant_featured", "merchant", id, ip,
				map[string]any{"merchant_id": id,
					"from": map[string]any{"featured": wasFeatured, "order": wasOrder},
					"to":   map[string]any{"featured": nowFeatured, "order": nowOrder}})
		}
	}
	// **وحدثُ نقلٍ مستقلٌّ حين يتبدّل المندوب** — بالمصدر والوجهة والفاعل والسبب،
	// فيُقرأ من يملك عمولةَ هذا المتجر مستقبلاً ولماذا تحوّل (RQ-transfer).
	if transfer {
		from := ""
		if fromRep != nil {
			from = *fromRep
		}
		reason := ""
		if in.TransferReason != nil {
			reason = strings.TrimSpace(*in.TransferReason)
		}
		s.auditDetail(ctx, actorID, "admin.merchant_rep_transfer", "merchant", id, ip,
			map[string]any{"merchant_id": id, "from_rep": from, "to_rep": *repID, "reason": reason})
	}
	return s.merchantByID(ctx, id)
}

// SetSettlementMethod يبدّل طريقةَ تسويةِ مستحقّاتِ المتجر — **الأدمنُ وحدَه.**
//
// **التغييرُ للطلبات الجديدةِ فقط** — لا يمسّ تسويةَ طلبٍ قائم (كلُّ طلبٍ يحمل
// لقطتَه). **والقفلُ على صفِّ المتجر** يتسلسل مع إنشاء الطلب: إمّا رأى الطلبُ
// القديمةَ أو الجديدةَ، لا فراغَ ولا خلط (البند ٥ / SET-06).
func (s *Service) SetSettlementMethod(ctx context.Context, actorID, id, method, ip string) (*Merchant, error) {
	return s.SetSettlementMethodAs(ctx, actorID, id, method, ip, "admin.merchant_settlement_update")
}

// SetSettlementMethodAs **القاعدةُ نفسُها لبابين** — الأدمنُ وصاحبُ المتجر (قرارُ المالك
// ٢٠٢٦-١٠-٠١: «تكون بإعدادات المتجر ويقدر يبدّلها»). **ويُقيَّد كلٌّ بفعله** —
// «بدّلها الأدمن» و«بدّلها صاحبُها» سؤالان يُسألان بعد شهر.
//
// **وللطلبات الجديدة وحدَها**: كلُّ بندٍ يحمل طريقتَه يومَ أُنشئ
// (`order_items.merchant_settlement_method`)، **والمستحقُّ النقديُّ القائمُ يبقى
// حتّى يُصرف.**
//
// **ومنذ ٢٠٢٦-١١-١٠ (القرار ٩) لا يقبل البابان إلّا «نقد»**: «محفظة» تُردّ برمزها
// (`settlement_wallet_removed`)، **و«نقد» يبقى تأكيداً لمتجرٍ لم يُسأل** (إعدادُه يعدّه ناقصاً).
// والهجرةُ ٠٥٣٣ حوّلت كلَّ متجرٍ «محفظة» إلى «نقد»، **ورصيدُ محفظته القديمُ يبقى ويُسحب.**
func (s *Service) SetSettlementMethodAs(ctx context.Context, actorID, id, method, ip, action string) (*Merchant, error) {
	if method == "wallet" {
		return nil, ErrSettlementWalletRemoved
	}
	if method != "cash" {
		return nil, ErrSettlementMethodInvalid
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var cur string
	if err := tx.QueryRow(ctx,
		`SELECT settlement_method FROM merchants WHERE id = $1 FOR UPDATE`, id).Scan(&cur); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, httpx.ErrNotFound
		}
		return nil, err
	}
	if _, err := tx.Exec(ctx,
		`UPDATE merchants SET settlement_method = $2, updated_at = now(),
		        settlement_confirmed_at = now(), settlement_confirmed_by = $3
		 WHERE id = $1`,
		id, method, confirmedBy(action)); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.auditDetail(ctx, actorID, action, "merchant", id, ip,
		map[string]any{"merchant_id": id, "from": cur, "to": method})
	return s.merchantByID(ctx, id)
}

// confirmedBy **مَن أكّد الاختيار** — من اسم الفعل: «merchant.» بابُ صاحبه، وما عداه اللوحة.
func confirmedBy(action string) string {
	if strings.HasPrefix(action, "merchant.") {
		return "merchant"
	}
	return "admin"
}

// MerchantByID متجرٌ بعينه — **لملفّه المفرد.**
//
// **والمتجرُ كيانٌ لا شخص**: له قائمةٌ وساعاتٌ وعمولةٌ ومخالفاتٌ ومبيعات،
// **وصاحبُه حسابٌ آخر.** فيلزمه ملفٌّ كما لزم الأشخاصَ ملفُّهم — وكانت كلُّ
// هذه في نوافذَ منبثقةٍ داخل جدول، **تُفتح واحدةً وتُغلق لتُفتح أخرى.**
func (s *Service) MerchantByID(ctx context.Context, id string) (*Merchant, error) {
	return s.merchantByID(ctx, id)
}

func (s *Service) merchantByID(ctx context.Context, id string) (*Merchant, error) {
	m, err := scanMerchant(s.db.QueryRow(ctx,
		merchantSelect("$2")+` WHERE m.id = $1`, id, s.banDays(ctx)))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	return m, err
}

// MerchantsByIDs **متاجرُ صفحةٍ كاملةً باستعلامٍ واحد** (تدقيقُ السوق ٢٠٢٦-١٠-٢٧) — كانت كلُّ بطاقةٍ
// في تبويب المتاجر تنادي `GET /merchants/{id}` وحدَها، **خمسون طلباً مع كلّ فتحٍ وكلّ تحديث.**
// **والصفُّ نفسُه الذي يردّه `MerchantByID`** — `merchantSelect` واحدةٌ فلا يفترقان.
func (s *Service) MerchantsByIDs(ctx context.Context, ids []string) (map[string]*Merchant, error) {
	out := map[string]*Merchant{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, merchantSelect("$2")+` WHERE m.id = ANY($1::uuid[])`, ids, s.banDays(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMerchant(rows)
		if err != nil {
			return nil, err
		}
		out[m.ID] = m
	}
	return out, rows.Err()
}

// resolveRep ينسب المتجر للمندوب صاحب كود الدعوة.
func (s *Service) resolveRep(ctx context.Context, repCode *string) (*string, error) {
	if repCode == nil || *repCode == "" {
		return nil, nil
	}
	user, err := s.identity.SalesRepByInviteCode(ctx, *repCode)
	if err != nil {
		return nil, err
	}
	return &user.ID, nil
}

// resolveOwner يجد/ينشئ حساب صاحب المتجر بدور merchant من رقم هاتفه.
func (s *Service) resolveOwner(ctx context.Context, actorID string, ownerPhone, ownerName, ownerPassword *string, ip string) (*string, error) {
	if ownerPhone == nil || strings.TrimSpace(*ownerPhone) == "" {
		return nil, nil
	}
	name := ""
	if ownerName != nil {
		name = strings.TrimSpace(*ownerName)
	}
	pass := ""
	if ownerPassword != nil {
		pass = *ownerPassword
	}
	user, err := s.identity.EnsureUserWithRole(ctx, actorID, *ownerPhone, "merchant", name, pass, ip)
	if err != nil {
		return nil, err
	}
	// **والاسمُ يُحفظ ولو كان الحسابُ قائماً** (بلاغُ المالك ٢٠٢٦-١٠-٢٠) — كان يُكتب
	// للحساب الجديد وحدَه، **فيكتبه الموظّفُ في التعديل ولا يتغيّر شيء.**
	if name != "" {
		_, _ = s.db.Exec(ctx, `UPDATE users SET full_name = $2, updated_at = now()
			WHERE id = $1 AND full_name IS DISTINCT FROM $2`, user.ID, name)
	}
	return &user.ID, nil
}

func (s *Service) audit(ctx context.Context, actorID, action, entity, entityID, ip string) {
	_, _ = s.db.Exec(ctx, `
		INSERT INTO audit_log (actor_user_id, action, entity, entity_id, ip)
		VALUES ($1, $2, $3, $4, $5)`, actorID, action, entity, entityID, ip)
}

// auditDetail **حدثُ تدقيقٍ يحمل تفاصيلَ في عمود `details`** — كنظيره في الخادم
// (`auditTx`)، لأحداثٍ لا يكفيها الفاعلُ والكيان (كنقل المتجر بين مندوبَين).
func (s *Service) auditDetail(ctx context.Context, actorID, action, entity, entityID, ip string, detail map[string]any) {
	var raw []byte
	if len(detail) > 0 {
		raw, _ = json.Marshal(detail)
	}
	_, _ = s.db.Exec(ctx, `
		INSERT INTO audit_log (actor_user_id, action, entity, entity_id, ip, details)
		VALUES ($1, $2, $3, $4, $5, $6)`, actorID, action, entity, entityID, ip, raw)
}

// auditCommissionChange **حدثُ تبديلِ نسبة عمولة المتجر بقيمتيه** (قرارُ المالك ٢٠٢٦-١١-٠٤) —
// للمكتب والمندوب معاً: من غيّر، ومن كم إلى كم، ومتى (وقتُ الصفّ). و`null` تعني «اتبع العامّ».
// **ولا حدثَ حين لا يتغيّر شيء.**
func (s *Service) auditCommissionChange(ctx context.Context, actorID, id, ip, by string, from, to *pricing.Percent2) {
	if (from == nil && to == nil) || (from != nil && to != nil && *from == *to) {
		return
	}
	s.auditDetail(ctx, actorID, "merchant.commission_change", "merchant", id, ip,
		map[string]any{"merchant_id": id, "from": from, "to": to, "by": by})
}

// ErrOwnerRequired **لا متجرَ بلا صاحب** — (قرارُ المالك ٢٠٢٦-٠٨-١٥).
//
// **ومتجرٌ يُنشأ بلا صاحبٍ يبدو سليماً في كلّ شاشة** — اسمُه وتصنيفُه
// وعنوانُه كاملة، **ولا يُكتشف نقصُه إلّا حين يقف طلبٌ عنده.**
var ErrOwnerRequired = httpx.NewError(http.StatusBadRequest,
	"owner_required", "errors.owner_required")

func isFKViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "22P02")
}
