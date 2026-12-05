package server

// تصفّحُ المنصة — **بالأصناف لا بالمتاجر.**
//
// # المسألة
//
// التصفّحُ كان «اختر متجراً ثمّ صنفاً»، **والزبونُ لا يفكّر هكذا**: يشتهي
// شاورما ولا يعرف من يصنع أفضلَها، ولا يريد أن يقارن بين عشرة مطاعم.
//
// # واسمُ المتجر يظهر على الصنف — **قرارُ المالك ٢٠٢٦-١٠-١٥**
//
// **كان المصدرُ محجوباً** خشيةَ أن يتّصل الزبونُ بالمطعم مباشرةً. **وعكس
// المالكُ القرارَ صراحةً**: كلُّ صنفٍ في شبكة التصفّح يحمل اسمَ متجره
// (`merchant_name`) ومعرّفَه (`merchant_id`). **والتصفّحُ يبقى بالأصناف لا
// بالمتاجر** — الاسمُ سطرٌ على البطاقة لا بابٌ للتصفّح.
//
// **وسعرُ الشراء وهامشُه يبقيان محجوبين** — ذاك قرارٌ آخرُ لم يُعكس.

import (
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/media"
	"github.com/servacode/rahalgo/backend/internal/offers"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/pricing"
)

// publicItem صنفٌ كما يراه الزبون — **باسم متجره** (قرارُ المالك ٢٠٢٦-١٠-١٥).
type publicItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Price       int64  `json:"price"`
	// MerchantID و`MerchantName` **مصدرُ الصنف** — سطرٌ تحت صورته في البطاقة.
	//
	// **كانا محجوبين منذ المرحلة الثانية، وعُكس القرارُ ٢٠٢٦-١٠-١٥.**
	MerchantID   string `json:"merchant_id"`
	MerchantName string `json:"merchant_name"`
	// PriceMayChange **متجرُ الصنف «أسعاره ممكن تتغيّر»** — به تُظهر السلّةُ التنبيهَ
	// (قرار المالك ٢٠٢٦-١٢-٠٦). إعلامٌ فقط.
	PriceMayChange bool `json:"price_may_change"`
	// ImageURL **الأصلُ للبطاقة، والمصغَّرةُ للمواضع الضيّقة.**
	//
	// المصغَّرةُ حدُّها ٤٠٠ بكسل، **وبطاقةٌ تمطّها تبهت** — وقد حدث في بطاقة
	// القسم قبلها، **وشكلٌ واحدٌ في الشاشتين يعني جودةً واحدة.**
	ImageURL      *string    `json:"image_url"`
	ImageThumbURL *string    `json:"image_thumb_url"`
	Available     bool       `json:"available"`
	SourceClosed  bool       `json:"source_closed"`
	SourceOpensAt *time.Time `json:"source_opens_at"`
	SectionID     string     `json:"section_id"`
	SectionName   string     `json:"section_name"`

	// PriceBefore سعرُ ما قبل الخصم — **وفارغٌ حين لا خصم.**
	//
	// **والمشطوبُ هو ما يجعل الخصمَ خصماً**: «٧٧٬٢٥٠» وحدَه رقمٌ، **و«١٠٣٬٠٠٠»
	// مشطوبةً فوقه توفيرٌ يُرى.**
	PriceBefore *int64 `json:"price_before"`
	// DiscountPercent نسبةُ الحسم — **تُقرأ بلمحةٍ قبل أن يُقارَن الرقمان.**
	DiscountPercent *int `json:"discount_percent"`
	// DiscountAmount **خصمٌ بمبلغٍ ثابت** — بديلُ النسبة لا رفيقُها
	// (قرارُ المالك ٢٠٢٦-٠٩-٣٠). **وأحدُهما `null` دائماً**، فالشاشةُ
	// تعرف أيَّ شارةٍ ترسم من أيّهما حضر.
	DiscountAmount *int64 `json:"discount_amount"`
	// OfferEndsAt **متى ينتهي الحسمُ الساري** (قرارُ المالك ٢٠٢٦-١١-١٣: «عداد جوا كلمة خصم») — لعدّاد
	// «باقي ٣ أيام» على بطاقة الخصم. **وفارغٌ: عرضٌ بلا نهاية فلا عدّاد.** عرضٌ لا حساب.
	OfferEndsAt *time.Time `json:"offer_ends_at,omitempty"`

	// PriceUSD و`PriceBeforeUSD` **السعرُ بالدولار للعرض** (قرارُ المالك ٢٠٢٦-١٠-١٢،
	// الخيار ١) — لمتجرٍ اختار أن يرى زبونُه أسعارَه بالدولار. **الليرةُ تبقى ما
	// يُدفع** (`Price`)، والدولارُ = الليرة ÷ سعر صرف المتجر لأقرب سنت.
	PriceUSD       *float64 `json:"price_usd,omitempty"`
	PriceBeforeUSD *float64 `json:"price_before_usd,omitempty"`
	// ExchangeRate سعرُ صرف المتجر — لعرض فروق الإضافات بالدولار. وغيابُه: ليرة.
	ExchangeRate *float64 `json:"exchange_rate,omitempty"`

	// HasOptions هل للصنف خياراتٌ تُختار قبل الطلب — **حجمٌ أو إضافات.**
	//
	// # ولماذا في قائمة القسم لا في نافذة الصنف وحدَها
	//
	// **الشاشةُ تحتاج أن تعرف قبل الضغطة** لا بعدها: صنفٌ بخياراتٍ يفتح
	// نافذةَ اختيارٍ، وصنفٌ بلا خياراتٍ يدخل السلّةَ مباشرةً. **ولو لم
	// تُعرف إلّا بنداءٍ لكلّ بطاقةٍ لَكانت عشرون بطاقةً عشرين نداءً.**
	//
	// **والمجموعةُ الإلزاميّةُ تُسقط الطلب** إن لم تُرسَل اختياراتُها
	// (`orders/service.go`: `chosen < min` → `ErrBadItems`) — **فالعلمُ
	// بها ليس زينةً بل شرطُ نجاحِ الطلب.**
	HasOptions bool `json:"has_options"`
}

// itemSelect ما يُقرأ لكلّ صنفٍ معروض.
//
// **وسعرُ البيع يُحسب في Go لا في SQL** — فالمعادلةُ في `pricing` وحدَها،
// **ولو كُتبت هنا لَافترقت عن حسبةِ الطلب** فيرى الزبونُ سعراً ويُحاسَب بغيره.
//
// # ولا مراجعةَ قبل الظهور
//
// **رُفعت مراجعةُ الأصناف** (قرارُ المالك ٢٠٢٦-١٠-٠٤، هجرة ٠٢٠٠): ما يضيفه
// المتجرُ يظهر فوراً، **فلا شرطَ «مُقَرّ» في التصفّح.**
// itemFrom الأعمدةُ والضمُّ بلا شرطِ ظهور — **كي تُعيد استعمالَه المفضّلةُ
// بشرطٍ آخر.**
//
// **والصنفُ الواحدُ يُقرأ بشكلٍ واحدٍ في كلّ شاشة**: القسمُ والبحثُ والنافذةُ
// والمفضّلة. **واستعلامٌ ثانٍ يشبهه يفترق عنه يوماً** — كما افترقت المفضّلةُ
// فقرأت عمودَ `price` الخام بدل سعر البيع، **فقالت للصنف الواحد رقمين.**
const itemFrom = `
	SELECT i.id, i.name, i.description, i.merchant_price, i.margin_override,
	       im.path, im.thumb_path,
	       -- **«متاح» تعني «يُطلب الآن» لا «لم يوقفه المتجر».**
	       --
	       -- **والشرطُ كان في WHERE وحدَه**: ما سقط منه لا يُعرض أصلاً،
	       -- **والمفضّلةُ تعرض ما سقط** — لأنّه يعود. فلو بقيت «متاح» عمودَ
	       -- المتجر وحدَه **لَظهر صنفُ متجرٍ موقوفٍ قابلاً للطلب.**
	       (i.available AND m.status = 'active' AND ps.active),
	       ps.id, ps.name, ps.margin_override,
	       ` + orders.OpenNowSQL + `, ` + orders.NextOpenSQL + `,
	       o.discount_percent, o.discount_amount,
	       -- **وجودُ خياراتٍ يُقرأ بوجودٍ لا بعدّ** — تقف عند أوّل صفٍّ
	       -- وتترك الباقي، **وعدٌّ كاملٌ لكلّ بطاقةٍ يقرأ ما لا يُعرض.**
	       EXISTS (SELECT 1 FROM modifier_groups g WHERE g.item_id = i.id),
	       -- **وسعرُ صرفٍ للعرض بالدولار** — لمن اختاره وكتب سعرَه، وإلّا فراغ.
	       CASE WHEN m.display_currency = 'USD' AND m.exchange_rate > 0
	            THEN m.exchange_rate::float8 END,
	       i.price_usd_cents,
	       -- **ومصدرُ الصنف** — اسمُ متجره يظهر على البطاقة (٢٠٢٦-١٠-١٥).
	       m.id, m.name, m.price_may_change
	FROM menu_items i
	JOIN merchants m ON m.id = i.merchant_id
	JOIN platform_sections ps ON ps.id = i.platform_section_id
	LEFT JOIN media im ON im.id = i.image_media_id
	-- **والخصمُ يُضمّ هنا لا يُنادى لكلّ صنف.**
	--
	-- **نداءٌ لكلّ بطاقةٍ يعني عشرين نداءً في شبكةٍ من عشرين** — وهذا
	-- الاستعلامُ يخدم القسمَ والصنفَ والبحث، **فالضمُّ مرّةً يكفي ثلاثتَها.**
	--
	-- **وشرطُ السريان مستوردٌ لا منسوخ** (offers.LiveCond): نسختان
	-- تفترقان يوماً **فيُعرض خصمٌ انتهى أو يُخفى خصمٌ سارٍ.**
	LEFT JOIN offers o
	       ON o.menu_item_id = i.id AND o.kind = 'discount' AND ` + offers.LiveCond

// itemSelect ما يُقرأ لكلّ صنفٍ معروضٍ في التصفّح.
const itemSelect = itemFrom + `
	WHERE m.status = 'active' AND ps.active`

// itemDetailSelect **نافذةُ الصنف بمعرّفه** — كالتصفّح، **ويُفتح فيها صنفُ متجر الجوائز**
// (قرارُ المالك ٢٠٢٦-١١-٢٣): صفحةُ الجوائز تفتح الصنفَ بالنافذة نفسِها. **ولا يظهر في قائمةٍ
// ولا بحثٍ أبداً** — هذا البابُ بالمعرّف وحدَه، وحارسُه `TestPRZ08_PrizeStoreHiddenEverywhere`.
var itemDetailSelect = strings.ReplaceAll(strings.ReplaceAll(itemFrom,
	"(i.available AND m.status = 'active' AND ps.active)",
	"(i.available AND m.status IN ('active', 'prize') AND ps.active)"),
	orders.OpenNowSQL, orders.OrderableNowSQL) + `
	WHERE m.status IN ('active', 'prize') AND ps.active`

// favoritesSelect أصنافُ صاحبِ الشاشة المحفوظة — **بالأعمدة نفسِها.**
//
// **والموقوفُ يبقى ويُقال عنه**: الصنفُ الذي رفعه المتجرُ من قائمته يسقط من
// الجدول نفسِه (`ON DELETE CASCADE`)، **والذي أوقفه مؤقّتاً يعود.**
const favoritesSelect = itemFrom + `
	JOIN user_favorites f ON f.menu_item_id = i.id
	WHERE f.user_id = $1 AND m.status <> 'prize'
	ORDER BY f.created_at DESC`

// markDown يُلبس الصنفَ خصمَه — **وموضعٌ واحدٌ لكلّ شاشةٍ يقرأها الزبون.**
//
// # لماذا وُجدت
//
// **الخصمُ كان يُطبَّق في موضعٍ واحدٍ من سبعة**: `orders.Create` تنزّل السعرَ
// في الدفتر، **وكلُّ شاشةٍ يقرأها الزبونُ تعرض السعرَ كاملاً** — بطاقةُ
// القسم، ونافذةُ الصنف، وزرُّ «أضف للسلّة»، والسلّةُ نفسُها.
//
// **وصفحةُ العروض وحدَها كانت تعرف** — لأنّها تحسبه بنفسها من جدول العروض.
//
// **فشهده المالكُ على شاشته** (٢٠٢٦-٠٨-٠٥): بطاقةٌ تقول «٧٧٬٢٥٠» بشارة
// «−٢٥٪»، **والنافذةُ فوقها تقول «أضف للسلّة — ١٠٣٬٠٠٠».** رقمان متناقضان
// في شاشةٍ واحدة.
//
// # والكذبُ هنا في الاتّجاه الآخر
//
// **الزبونُ يُقال له أكثرَ ممّا يدفع** — وهو أهونُ من عكسه، **لكنّ الخصمَ
// الذي لا يُرى لا يُغري**، وهو كلُّ سببِ وجوده. **وخصمٌ يُدفع من هامشنا ولا
// يجلب طلباً خسارةٌ بلا مقابل.**
//
// # وحسبةٌ واحدة
//
// `offers.AfterDiscount` هي عينُها التي يستعملها المحرّكُ عند بناء الطلب —
// **ولو حُسبت هنا بيدٍ لَافترق المعروضُ عن المقبوض** بتقريبٍ أو كسر.
func markDown(it *publicItem, pct *int, amt *int64) {
	before := it.Price
	// **والحسبةُ واحدةٌ لأيّ طريقة** (`offers.AfterCut`) — **ولو حُسبت
	// هنا بيدٍ لَافترق المعروضُ عن المقبوض** بتقريبٍ أو كسر.
	it.Price = offers.AfterCut(before, pct, amt)
	// **وخصمٌ لا يغيّر الرقمَ لا يُعرض** — «−١٪» على ألفٍ توفيرُ عشرة،
	// **وشارةٌ بلا فرقٍ في الرقم تُقرأ خدعة.**
	if it.Price >= before {
		it.Price = before
		return
	}
	it.PriceBefore = &before
	it.DiscountPercent = pct
	it.DiscountAmount = amt
}

// inDollars **يُلبس الصنفَ سعرَه بالدولار للعرض** (الخيار ١، ٢٠٢٦-١٠-١٢).
//
// **صنفٌ كتبه المتجرُ بالدولار يُعرض بدولاره نفسِه** ما دام ما يُدفع هو سعرَه
// (بلا هامشٍ ولا خصم) — كتب ١٫٧٥ فيرى الزبونُ ١٫٧٥، **لا ١٫٧٤ عائدةً من ليرةٍ
// دُوّرت.** **وما عداه** — ليريٌّ، أو عليه هامشٌ أو خصم — **دولارُه الليرةُ ÷ سعرِ
// الصرف بالسنت**: ١٧٥ ÷ ١١٥ = ١٫٥٢. (ملاحظتا المالك ٢٠٢٦-١٠-١٢.)
func inDollars(it *publicItem, cost int64, usdCents *int64) {
	if it.ExchangeRate == nil || *it.ExchangeRate <= 0 {
		it.ExchangeRate = nil
		return
	}
	if usdCents != nil && it.Price == cost && it.PriceBefore == nil {
		v := float64(*usdCents) / 100
		it.PriceUSD = &v
		return
	}
	it.PriceUSD = sypToUSD(it.Price, *it.ExchangeRate)
	if it.PriceBefore != nil {
		if usdCents != nil && *it.PriceBefore == cost {
			v := float64(*usdCents) / 100
			it.PriceBeforeUSD = &v
		} else {
			it.PriceBeforeUSD = sypToUSD(*it.PriceBefore, *it.ExchangeRate)
		}
	}
}

// sypToUSD الليرةُ بسعر الصرف ⇒ دولارٌ **بالسنت كما هو** — للعرض وحدَه. (قرارُ المالك
// ٢٠٢٦-١٠-١٢: «ما بدنا نقرّب… المتجر يركّز ع السنتات» — لا تدوير لأقرب ٥.)
func sypToUSD(syp int64, rate float64) *float64 {
	v := math.Round(float64(syp)/rate*100) / 100
	return &v
}

func (s *Server) scanItems(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	out, err := s.queryItems(r, sql, args...)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

// queryItems **يقرأ أصنافاً بأعمدة `itemSelect` ويُلبسها سعرَها وخصمَها ودولارَها.**
//
// **وموضعٌ واحدٌ لكلّ قائمة** — القسمُ والبحثُ وصفحةُ المتجر (٢٠٢٦-١٠-١٨):
// **وبطاقةٌ تُقرأ بشكلين تفترق يوماً.**
func (s *Server) queryItems(r *http.Request, sql string, args ...any) ([]publicItem, error) {
	rule := pricing.RuleFrom(r.Context(), s.settings)
	rows, err := s.pg.Query(r.Context(), sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []publicItem{}
	for rows.Next() {
		var it publicItem
		var cost int64
		var itemMargin, sectionMargin *int64
		var open bool
		var opensAt *time.Time
		var pct *int
		var amt *int64
		var usdCents *int64
		if err := rows.Scan(&it.ID, &it.Name, &it.Description, &cost, &itemMargin,
			&it.ImageURL, &it.ImageThumbURL, &it.Available, &it.SectionID, &it.SectionName,
			&sectionMargin, &open, &opensAt, &pct, &amt, &it.HasOptions, &it.ExchangeRate, &usdCents,
			&it.MerchantID, &it.MerchantName, &it.PriceMayChange); err != nil {
			return nil, err
		}
		it.Price = rule.SalePrice(cost, itemMargin, sectionMargin)
		markDown(&it, pct, amt)
		inDollars(&it, cost, usdCents)
		it.ImageURL = media.URLForPtr(it.ImageURL)
		it.ImageThumbURL = media.URLForPtr(it.ImageThumbURL)
		it.SourceClosed = !open
		if !open {
			it.SourceOpensAt = opensAt
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.fillOfferEnds(r, out); err != nil {
		return nil, err
	}
	return out, nil
}

// fillOfferEnds **يكتب نهايةَ الحسم الساري لكلّ صنفٍ عليه حسم** — بنداءٍ واحدٍ للقائمة كلِّها،
// وبشرط السريان الواحد (`offers.LiveCond`). **وعرضٌ بلا نهايةٍ لا يُكتب له شيء.**
func (s *Server) fillOfferEnds(r *http.Request, items []publicItem) error {
	var ids []string
	idx := map[string][]int{}
	for i := range items {
		if items[i].DiscountPercent != nil || items[i].DiscountAmount != nil {
			ids = append(ids, items[i].ID)
			idx[items[i].ID] = append(idx[items[i].ID], i)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pg.Query(r.Context(), `
		SELECT o.menu_item_id::text, min(o.ends_at)
		FROM offers o
		WHERE o.menu_item_id = ANY($1::uuid[]) AND o.kind = 'discount' AND o.ends_at IS NOT NULL
		  AND `+offers.LiveCond+`
		GROUP BY 1`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var ends time.Time
		if err := rows.Scan(&id, &ends); err != nil {
			return err
		}
		for _, i := range idx[id] {
			e := ends
			items[i].OfferEndsAt = &e
		}
	}
	return rows.Err()
}

// handlePublicSections أقسامُ المنصة وعددُ ما فيها.
//
// **والعددُ لما هو متاحٌ الآن لا لكلّ ما سُجّل.** قسمٌ يقول «١٢ صنفاً» ثمّ
// يُفتح على ثلاثةٍ **يجعل الزبونَ يشكّ في كلّ رقمٍ بعده** — وقد نام تسعةٌ منها
// مع مصادرها.
func (s *Server) handlePublicSections(w http.ResponseWriter, r *http.Request) {
	out, err := s.publicSections(r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"sections": out})
}

// publicSection قسمٌ كما يراه الزبون.
type publicSection struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
	// ImageURL **صورةُ القسم — وهي هويّتُه عند الزبون.**
	//
	// **والسوقُ يُتصفَّح بالصور لا بالرموز**: الزبونُ يعرف الشاورما من صورتها
	// قبل أن يقرأ اسمَها، **ورمزٌ رماديٌّ لعشرة أقسامٍ يجعلها كلَّها شيئاً
	// واحداً.** (قرارُ المالك ٢٠٢٦-٠٨-٠٤.)
	//
	// **والأصلُ لا المصغَّرة**: المصغَّرةُ حدُّها ٤٠٠ بكسل، **وبطاقةٌ تمطّها
	// تبهت.** والمصغَّرةُ تبقى للمواضع الضيّقة.
	ImageURL      *string `json:"image_url"`
	ImageThumbURL *string `json:"image_thumb_url"`
	// Count **وجودُ محتوىً يخصّ مدينةَ الزبون** — **لا ما يُطلب الآن.**
	//
	// **وبه تُبنى بنيةُ السوق**: **قسمٌ عدُّه صفرٌ لا محتوى له أصلاً،
	// فيُخفى** — **وقسمٌ له محتوىً يبقى وإن كانت متاجرُه نائمة.**
	//
	// **وشرطُه شرطُ `itemSelect` عينُه** — **فما يُعَدّ هو ما يُفتح.**
	Count int `json:"count"`
	// OrderableNow **ما يُطلب في هذه اللحظة** — دوامٌ وإتاحةٌ وإغلاقٌ طارئ.
	//
	// **وهي حالٌ تُقال لا بنيةٌ تُخفي** (قرارُ المالك ٢٠٢٦-٠٩-١٦).
	OrderableNow int `json:"orderable_now"`
}

// publicSections **مصدرُ الحقيقة الواحد لأقسام الزبون.**
//
// # لماذا دالّةٌ لا استعلامان
//
// كان الاستعلامُ مكتوباً مرّتين: هنا وفي `handlePublicHome`. **فأُضيفت الصورةُ
// في أحدهما وحدَه** — ونقطةُ الأقسام تُخرجها، **والرئيسيةُ لا**. والرئيسيةُ هي
// ما يفتحه الزبون، **فبقيت الصورُ لا تظهر بعد أن رُفعت وأُصلحت الروابط.**
// كشفه المالكُ بتكرار الملاحظة: «الصورُ يجب أن تظهر بالموقع كما هي بالقسم».
//
// **وهي عائلةُ الخلل نفسُها التي طاردناها اليوم في التوصيل والمخالفات** —
// وقعتُ فيها بيدي هذه المرّة.
func (s *Server) publicSections(r *http.Request) ([]publicSection, error) {
	// **وعدُّ القسمِ يعدُّ ما يصلُه هو** — **وقسمٌ يعد ثلاثين ثمّ يُفتح
	// فارغاً يُقرأ عطباً.**
	//
	// **والشرطُ في `ON` لا في `WHERE`**: القسمُ يبقى في القائمة بعدّادٍ
	// صفر، **و`WHERE` على ضمٍّ خارجيٍّ يمحو القسمَ نفسَه.**
	where, geo := s.cityWhere(r.Context(), scopeFrom(r), 1)
	// **والصنفُ يُعدّ إن كان متجرُه عاملاً — في المدينة وخارجها** (٢٠٢٦-١٠-١٣):
	// كان الشرطُ مع المدينة وحدَها، فصنفُ متجرٍ موقوفٍ يُبقي قسمَه ظاهراً.
	seen := " AND m.id IS NOT NULL AND i.approved"
	// ══════════════════════════════════════════════════════════════════
	// **ووجودُ المحتوى غيرُ إمكانِ الطلب الآن** (`PL-D`، ٢٠٢٦-٠٩-١٦)
	// ══════════════════════════════════════════════════════════════════
	//
	// **وكان العدُّ يشترط `OpenNowSQL`** — **أي «مفتوحٌ في هذه الدقيقة»**
	// — **فيصير صفراً لكلّ قسمٍ بعد إغلاق المتاجر.**
	//
	// **وهو نقيضُ ما كُتب لأجله**: **العدُّ وُضع كي لا «يعدَّ ثلاثين ثمّ
	// يُفتح فارغاً»** — **وبالدوام يفعل العكس تماماً: يعدّ صفراً
	// والقسمُ يُفتح بخمسة.** **و`itemSelect` لا يشترط الدوامَ أصلاً.**
	// (قِيس على التجهيز ٢٠٢٦-٠٩-١٦: الساعةُ ٢٢:٣٦ فالعدُّ ٥، ولو كانت
	//  ٠٢:٠٠ لصار صفراً في الأقسام التسعة كلِّها.)
	//
	// **وقرارُ المالك** (٢٠٢٦-٠٩-١٦): **إغلاقُ المتجر بالساعة لا يمحو
	// بنيةَ السوق** — **والأقسامُ تُبنى على وجود محتوىً يخصّ مدينةَ
	// الزبون، وحالُ الطلب تُقال فوقَها لا تُخفيها.**
	//
	// **فصارا عددين**: **`count` وجودٌ — بشرط `itemSelect` عينِه**
	// (منشورٌ · ومتجرُه عاملٌ · وقسمُه مُفعَّل) — **و`orderable_now`
	// ما يُطلب في هذه اللحظة.** **ولا محرّكَ إتاحةٍ ثانٍ.**
	rows, err := s.pg.Query(r.Context(), `
		SELECT ps.id, ps.name, ps.icon, sm.path, sm.thumb_path,
		       count(i.id) FILTER (WHERE true`+seen+`),
		       count(i.id) FILTER (WHERE i.available AND `+orders.OpenNowSQL+seen+`)
		FROM platform_sections ps
		LEFT JOIN menu_items i ON i.platform_section_id = ps.id
		LEFT JOIN merchants m ON m.id = i.merchant_id AND m.status = 'active'`+where+`
		LEFT JOIN media sm ON sm.id = ps.image_media_id
		WHERE ps.active
		GROUP BY ps.id, ps.name, ps.icon, sm.path, sm.thumb_path, ps.sort_order
		ORDER BY ps.sort_order, ps.name`, geo...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []publicSection{}
	for rows.Next() {
		var x publicSection
		if err := rows.Scan(&x.ID, &x.Name, &x.Icon, &x.ImageURL,
			&x.ImageThumbURL, &x.Count, &x.OrderableNow); err != nil {
			return nil, err
		}
		// **والقسمُ الفارغُ لا يُعرض للزبون** (قرارُ المالك ٢٠٢٦-١٠-١٣: «لازم
		// ما يظهر إلا الأقسام اللي فيها أصناف، أقل شي صنف واحد») — كانت
		// الأقسامُ الثلاثةُ والأربعون كلُّها في الشريط، **وأكثرُها يُفتح فارغاً.**
		// والتطبيقُ يعرض ما يصله، **فالتصفيةُ هنا تصل كلَّ نسخةٍ بلا تحديث.**
		if x.Count == 0 {
			continue
		}
		x.ImageURL = media.URLForPtr(x.ImageURL)
		x.ImageThumbURL = media.URLForPtr(x.ImageThumbURL)
		out = append(out, x)
	}
	return out, rows.Err()
}

// handlePublicSectionItems أصنافُ قسمٍ — **من كلّ المصادر مختلطةً.**
//
// **والمتاحُ أوّلاً لا الأرخصُ أوّلاً.** ترتيبٌ بالسعر يجعل الزبونَ يقارن
// **وهو ما لا نريده**: الأصنافُ عندنا لا عند متاجر، والفرقُ في السعر فرقُ
// صنفٍ لا فرقُ بائع. **والنائمُ يُعرض آخراً ولا يُخفى** — من رآه عرف أنّه
// موجودٌ وعاد له.
func (s *Server) handlePublicSectionItems(w http.ResponseWriter, r *http.Request) {
	// ══════════════════════════════════════════════════════════════════
	// **وقسمٌ لا وجودَ له يُردّ ٤٠٤ لا قائمةً فارغة**
	// ══════════════════════════════════════════════════════════════════
	//
	// (تدقيقُ الإطلاق ٢٠٢٦-٠٨-١٩ — BUG-005: جُرّب معرّفٌ وهميٌّ فرُدَّ
	//  ٢٠٠ بقائمةٍ فارغة.)
	//
	// **و«فارغٌ» و«لا وجودَ له» جوابان لمعنيين** — والشاشةُ تقول «لا
	// أصنافَ في هذا القسم بعد» في الحالين، **فيُقرأ عطبُ رابطٍ نفادَ
	// بضاعة.**
	//
	// **ورابطٌ قديمٌ لقسمٍ حُذف يبقى صالحاً في الظاهر** — ولا شيءَ
	// يقول لصاحبه أن يعود.
	id := chi.URLParam(r, "id")
	if !isUUID(id) {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	var exists bool
	if err := s.pg.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM platform_sections WHERE id = $1::uuid AND active)`,
		id).Scan(&exists); err != nil {
		s.respondErr(w, err)
		return
	}
	if !exists {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	// **وسوقُ مدينته وحدَه** — انظر `city_filter.go`. **ولا موضعَ يعني
	// لا ترشيح**، فيبقى العميلُ القديمُ يرى ما كان يرى.
	where, geo := s.cityWhere(r.Context(), scopeFrom(r), 2)
	args := append([]any{id}, geo...)
	s.scanItems(w, r, itemSelect+`
		  AND ps.id = $1`+where+`
		ORDER BY (i.available AND `+orders.OpenNowSQL+`) DESC, i.sort_order, i.name
		LIMIT 200`, args...)
}

// handlePublicAllItems **أصنافُ السوق كلُّها بلا قسم** — ما تعرضه الرئيسيةُ حين لا يُختار قسم
// (ملاحظة المالك ٢٠٢٦-١١-١١: دائرةٌ مختارةٌ وشبكةٌ من كلّ الأقسام لا تتّفقان؛ فالافتراضُ
// بلا اختيار والشبكةُ للكلّ، والضغطةُ تُرشّح والثانيةُ تمحو). **وسوقُ مدينته وحدَه كالقسم.**
func (s *Server) handlePublicAllItems(w http.ResponseWriter, r *http.Request) {
	where, geo := s.cityWhere(r.Context(), scopeFrom(r), 1)
	// **«?offers=1»: ما عليه حسمٌ ساريٌ وحدَه** — صفحةُ العروض بالبطاقات نفسِها
	// والشبكةِ نفسِها كالتسوّق (ملاحظةُ المالك ٢٠٢٦-١١-١٣).
	if r.URL.Query().Get("offers") == "1" {
		where += storeOffersCond
	}
	s.scanItems(w, r, itemSelect+where+`
		ORDER BY (i.available AND `+orders.OpenNowSQL+`) DESC, ps.sort_order, i.sort_order, i.name
		LIMIT 200`, geo...)
}

// handlePublicItem صنفٌ واحدٌ بتفصيله — **صفحةُ الصنف.**
func (s *Server) handlePublicItem(w http.ResponseWriter, r *http.Request) {
	rule := pricing.RuleFrom(r.Context(), s.settings)
	var it publicItem
	var cost int64
	var itemMargin, sectionMargin *int64
	var open bool
	var opensAt *time.Time
	var pct *int
	var amt *int64
	var usdCents *int64
	if err := s.pg.QueryRow(r.Context(), itemDetailSelect+` AND i.id = $1`,
		chi.URLParam(r, "id")).
		Scan(&it.ID, &it.Name, &it.Description, &cost, &itemMargin,
			&it.ImageURL, &it.ImageThumbURL, &it.Available, &it.SectionID, &it.SectionName,
			&sectionMargin, &open, &opensAt, &pct, &amt, &it.HasOptions, &it.ExchangeRate, &usdCents,
			&it.MerchantID, &it.MerchantName, &it.PriceMayChange); err != nil {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	it.Price = rule.SalePrice(cost, itemMargin, sectionMargin)
	markDown(&it, pct, amt)
	inDollars(&it, cost, usdCents)
	it.ImageURL = media.URLForPtr(it.ImageURL)
	it.ImageThumbURL = media.URLForPtr(it.ImageThumbURL)
	it.SourceClosed = !open
	if !open {
		it.SourceOpensAt = opensAt
	}
	one := []publicItem{it}
	if err := s.fillOfferEnds(r, one); err != nil {
		s.respondErr(w, err)
		return
	}
	it = one[0]

	// **والخياراتُ تُقرأ معه** — «حجم» و«إضافات»، وهي جزءٌ من سعره.
	groups, err := s.catalog.ItemModifiers(r.Context(), it.ID)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **وفروقُ الإضافات بالدولار لمتجرٍ يعرض بالدولار** (٢٠٢٦-١٠-١٢) — الدولاريّةُ
	// بدولارها، والليريّةُ مقسومةً لأقرب ٥ سنتات. **ولغيره لا دولار.**
	for gi := range groups {
		for oi := range groups[gi].Options {
			o := &groups[gi].Options[oi]
			switch {
			case it.ExchangeRate == nil:
				o.PriceDeltaUSD = nil
			case o.PriceDeltaUSD == nil:
				o.PriceDeltaUSD = sypToUSD(o.PriceDelta, *it.ExchangeRate)
			}
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"item": it, "modifiers": groups})
}

// handleSearchItems بحثٌ بالأصناف **ومعه المتاجرُ المطابقةُ باسمها** (حقل stores).
//
// **ومن يشتهي صنفاً لا يعرف اسم المتجر الذي يصنعه.** والبحثُ القديم كان يعيد
// متاجر ويقول «طابق في: شاورما، فروج» — **فيُقرأ اسمُ المتجر أوّلاً وهو ما
// نخفيه**، ويُطلب من الزبون خطوةٌ زائدة: يفتح المتجرَ ثمّ يبحث فيه ثانيةً.
func (s *Server) handleSearchItems(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 {
		httpx.JSON(w, http.StatusOK, map[string]any{"items": []publicItem{}, "stores": []featuredStore{}})
		return
	}
	// **والمتاجرُ المطابقةُ باسمها تُردّ بجانب الأصناف** (إضافةٌ: التطبيقاتُ القديمة تتجاهل الحقل).
	stores, err := s.searchStores(r, q)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **والبحثُ في سوقِ مدينته أيضاً** — **وبحثٌ يجد ما لا يُطلب أسوأُ
	// من بحثٍ لا يجد.**
	where, geo := s.cityWhere(r.Context(), scopeFrom(r), 2)
	args := append([]any{q}, geo...)
	out, err := s.queryItems(r, itemSelect+`
		  AND (i.name ILIKE '%'||$1||'%' OR ps.name ILIKE '%'||$1||'%')`+where+`
		ORDER BY (i.name ILIKE $1||'%') DESC,
		         (i.available AND `+orders.OpenNowSQL+`) DESC, i.name
		LIMIT 60`, args...)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out, "stores": stores})
}
