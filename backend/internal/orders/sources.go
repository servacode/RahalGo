package orders

// مصادرُ الطلب — **متجرٌ واحدٌ في ذهن الزبون، مطابخُ في دفترنا.**
//
// # القرار
//
//	سقفُ مصدرين          ·  في الإعدادات
//	شرطُ قربٍ بينهما      ·  التكلفةُ في المسافة لا في العدد
//	رسمُ مصدرٍ إضافيّ     ·  صفرٌ داخل نصف القطر، محسوبٌ خارجه
//	ولا سقفَ للأصناف     ·  عائلةٌ تطلب خمسةً من مطبخٍ واحد
//
// **والقيدُ الحقيقيُّ «قريب» لا «كم»**: مصدران متجاوران وقفةٌ زائدةٌ بدقيقتين،
// **ومصدران على طرفَي المدينة رحلتان.** والعددُ وحدَه لا يفرّق بينهما.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/servacode/rahalgo/backend/internal/pricing"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
)

// sourceHas **أهذا المعرّفُ أحدُ مصادر الأصناف الحقيقيّة؟** — `CUST-DEF-003`.
//
// **والمقارنةُ بلا حسّاسيّة حرف** — معرّفاتُ القاعدة صغيرةٌ قانونيّة، ومن أرسل
// المتجرَ الصحيحَ بحروفٍ كبيرةٍ لا يُرفض، **ومن أرسل غريباً يُرفض.**
func sourceHas(ids []string, id string) bool {
	for _, s := range ids {
		if strings.EqualFold(s, id) {
			return true
		}
	}
	return false
}

// Sources مصادرُ أصنافٍ، مرتّبةً بالأوّلِ ظهوراً في السلّة.
//
// **والترتيبُ ليس تجميلاً**: الأوّلُ يصير `orders.merchant_id` — **أوّلَ محطّةٍ
// للسائق**. ومن اختاره الزبونُ أوّلاً هو الأقربُ إلى ما يريد، **وطعامُه أولى
// بأن يُحمل أخيراً**… لا: **بل أوّلاً يُستلم لأنه أكثرُ ما في الطلب غالباً**،
// والقربُ يجعل الفرقَ دقائق.
type Sources struct {
	// IDs معرّفاتُ المتاجر بلا تكرار.
	IDs []string
	// FarApart المسافةُ بينها تتجاوز نصفَ القطر القريب.
	FarApart bool
	// MaxMeters أبعدُ ما بين مصدرين.
	MaxMeters float64
}

// SourcesOf يقرأ مصادرَ الأصناف ويقيسُ ما بينها.
//
// **ويُقرأ من `menu_items` لا من السلّة**: السلّةُ في المتصفّح **ولا تعرف
// المصادر أصلاً** — أخفيناها عنها عمداً. **والخادمُ يعرف.**
func (s *Service) SourcesOf(ctx context.Context, q dbtx.Querier, items []ItemInput) (*Sources, error) {
	if len(items) == 0 {
		return nil, ErrBadItems
	}
	// **ومعرّفٌ ليس معرّفاً يُردّ هنا لا في القاعدة.**
	//
	// (كشفه فحصٌ شاملٌ ٢٠٢٦-٠٨-٠٨: نصٌّ مكانَ معرّفٍ يردّ ٥٠٠ لا ٤٠٠.)
	//
	// **وبوستغرس يرفضه بخطأٍ داخليّ** (22P02) فيصل المستعملَ «حدث خطأٌ غيرُ
	// متوقّع» — **وهو متوقّعٌ تماماً**، ويُسجَّل في سجلّ الأخطاء كأنّه عطبُ
	// خادمٍ فيُطارَد.
	ids := make([]string, 0, len(items))
	for _, it := range items {
		if _, err := uuid.Parse(it.MenuItemID); err != nil {
			return nil, ErrBadItems
		}
		ids = append(ids, it.MenuItemID)
	}

	// **الترتيبُ بأوّلِ ظهورٍ في السلّة** — لا بترتيب القاعدة العشوائيّ.
	//
	// ولولاه لَتغيّرت المحطّةُ الأولى بين نداءين لنفس السلّة، **فيرى الزبونُ
	// رسماً ثمّ رسماً آخر بلا أن يغيّر شيئاً.**
	rows, err := q.Query(ctx, `
		SELECT DISTINCT ON (mi.merchant_id) mi.merchant_id::text,
		       array_position($1::uuid[], mi.id)
		FROM menu_items mi
		WHERE mi.id = ANY($1::uuid[])
		ORDER BY mi.merchant_id, array_position($1::uuid[], mi.id)`, ids)
	if err != nil {
		return nil, err
	}
	type row struct {
		id  string
		pos int
	}
	found := []row{}
	for rows.Next() {
		var x row
		if err := rows.Scan(&x.id, &x.pos); err != nil {
			rows.Close()
			return nil, err
		}
		found = append(found, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, ErrBadItems
	}
	// ترتيبٌ بأوّل ظهور — القائمةُ قصيرةٌ دائماً (مصدران أو ثلاثة).
	for i := 1; i < len(found); i++ {
		for j := i; j > 0 && found[j].pos < found[j-1].pos; j-- {
			found[j], found[j-1] = found[j-1], found[j]
		}
	}

	out := &Sources{IDs: make([]string, 0, len(found))}
	for _, x := range found {
		out.IDs = append(out.IDs, x.id)
	}
	if len(out.IDs) < 2 {
		return out, nil
	}

	// **أبعدُ ما بين مصدرين** — لا متوسّطُها.
	//
	// ثلاثةُ مطابخَ اثنان منها متجاوران والثالثُ بعيد **رحلتان لا واحدة**،
	// **والمتوسّطُ يخفي البعيدَ خلف القريبين.**
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(max(ST_Distance(a.location, b.location)), 0)
		FROM merchants a JOIN merchants b ON b.id > a.id
		WHERE a.id = ANY($1::uuid[]) AND b.id = ANY($1::uuid[])
		  AND a.location IS NOT NULL AND b.location IS NOT NULL`,
		out.IDs).Scan(&out.MaxMeters); err != nil {
		return nil, err
	}
	out.FarApart = out.MaxMeters > float64(s.sourceProximityM(ctx))
	return out, nil
}

// maxSources سقفُ المصادر — **في الإعدادات لا في الشيفرة** (قرار المالك).
//
// **وسقفٌ فوق الواحد لا يسري حتّى تُفرض نسخةُ السائق التي تعرف المحطّات**
// (`MultiStopReady`، ٢٠٢٦-١١-٠٥) — **فالتسعيرةُ تقول «متجرٌ واحد» والإنشاءُ
// يردّ الثاني بـ`too_many_sources`**، كما يقع اليومَ والسقفُ واحد.
//
// **و`q` منفّذُ القراءة** — معاملةُ الإنشاء أو المَسبَح (`XG-46`).
func (s *Service) maxSources(ctx context.Context, q dbtx.Querier) int {
	n := int(s.settingInt(ctx, "orders.max_sources"))
	if n > 1 && !s.MultiStopReady(ctx, q) {
		return 1
	}
	return n
}

// sourceProximityM نصفُ قطر القرب بالأمتار.
func (s *Service) sourceProximityM(ctx context.Context) int64 {
	return s.settingInt(ctx, "orders.source_proximity_m")
}

// extraSourceFee رسمُ المصدر الإضافيّ — **ويُضاف مرّةً لكلّ مصدرٍ بعد الأوّل.**
//
// **وصفرٌ داخل نصف القطر**: وقفةٌ زائدةٌ بدقيقتين لا تكلّف شيئاً يُذكر،
// **ورسمٌ يُؤخذ بلا تكلفةٍ رسمٌ يُشعر الزبونَ أنه يُعاقَب على اختياره.**
//
// ══════════════════════════════════════════════════════════════════════
// **وبعدها نسبةٌ من أجرة التوصيل بحسب البُعد** (قرارُ المالك ٢٠٢٦-١٠-١٤)
// ══════════════════════════════════════════════════════════════════════
//
// «اذا المسافة كذا نص الاجرة، اذا اكبر تكون اجرة كاملة، ونحن نحدد هالشي
// من لوحة التحكم.» **فثلاثُ درجات**: قريبٌ بلا زيادة (`source_proximity_m`)،
// ومتوسّطٌ بنسبةٍ (`source_mid_percent`، نصفٌ افتراضاً)، وأبعدُ من
// `source_far_m` بنسبةٍ ثانية (`source_far_percent`، أجرةٌ كاملة). **والنسبةُ من
// أجرة توصيل الطلب نفسِه** — `base` — **والمبلغُ الثابتُ القديمُ يُضاف فوقها.**
func (s *Service) extraSourceFee(ctx context.Context, src *Sources, base int64) int64 {
	if src == nil || len(src.IDs) < 2 || !src.FarApart || s.settings == nil {
		return 0
	}
	pct := s.settings.GetInt(ctx, "orders.source_mid_percent")
	if src.MaxMeters > float64(s.settingInt(ctx, "orders.source_far_m")) {
		pct = s.settings.GetInt(ctx, "orders.source_far_percent")
	}
	per := base*pct/100 + s.settings.GetInt(ctx, "orders.extra_source_fee")
	return per * int64(len(src.IDs)-1)
}

// QuoteResult تسعيرةُ سلّةٍ قبل الطلب.
type QuoteResult struct {
	// Blocked **لا تُسعَّر هذه السلّةُ حتّى يُحسَم ما تبدّل.**
	//
	// **ولا يُعرَض مجموعٌ حينها** — **وصفرٌ يُقرأ سعراً**، **وجمعُ ما
	// صحّ وحدَه يُقرأ حذفاً صامتاً للباقي.**
	Blocked bool `json:"blocked,omitempty"`

	// Changes **ما تبدّل منذ أن رآه** — انظر `changes.go`.
	//
	// **وفارغةٌ حين لم يُرسِل ما كان يرى** — **فعميلٌ قديمٌ يبقى كما
	// كان.**
	Changes []Change `json:"changes,omitempty"`

	Subtotal int64 `json:"subtotal"`
	// DeliveryFee الرسمُ كاملاً — أساسُ المنطقة زائدَ رسمِ المصادر.
	DeliveryFee int64 `json:"delivery_fee"`
	// BaseFee أساسُ المنطقة وحدَه — **ليُرى الفرقُ ويُفهَم سببُه.**
	//
	// رقمٌ واحدٌ يرتفع بلا تفسير يُقرأ زيادةً بلا سبب، **ورقمان يقولان
	// «هذا للمنطقة وهذا لأنك اخترت من مكانين» يُقرآن حساباً.**
	BaseFee int64 `json:"base_fee"`
	// SourcesFee ما زِيد لأجل المصادر الإضافية — وصفرٌ حين لا يكلّف.
	SourcesFee int64 `json:"sources_fee"`
	Total      int64 `json:"total"`
	// FreeWaived **ما أُعفي منه بعرض التوصيل المجانيّ** (٢٠٢٦-١٠-٢٣) — و`DeliveryFee` بعده.
	FreeWaived int64 `json:"free_waived,omitempty"`
	// FreeSource **مصدرُ الإعفاء** — `campaign` أو `stamp` (بطاقة رحّال غو) أو `daily` (كرت اليوم).
	FreeSource string `json:"free_source,omitempty"`
	// PrizeOrder **سلّةٌ من متجر الجوائز** — توصيلُها على المنصّة (`FreeWaived`) و`PrizeDiscount`
	// ما يُدفع من رصيد الجوائز (`min(الرصيد، البضاعة)`)، و`Total` بعدهما.
	PrizeOrder    bool  `json:"prize_order,omitempty"`
	PrizeDiscount int64 `json:"prize_discount"`

	// ══════════════════════════════════════════════════════════════
	// **وأيُوصَّل إلى هذه النقطة؟** (٢٠٢٦-٠٩-١٣)
	// ══════════════════════════════════════════════════════════════
	//
	// **وكانت التسعيرةُ تصمت**: خارجَ التغطية تضع الرسمَ صفراً وتردّ
	// ٢٠٠ — **فالسلّةُ تُعلن سعراً لعنوانٍ لن نُوصّل إليه**، ويُردّ
	// الطلبُ عند الإتمام. **وقِيس ٢٠٢٦-٠٩-١٣: التسعيرةُ ٢٠٠ لدمشق
	// والإنشاءُ `out_of_zone`.**
	//
	// **والتسعيرةُ لا تُسقَط بخطأ** — **وسلّةٌ تنهار لأنّ الدبّوسَ لم
	// يُوضع بعد سلّةٌ لا تُستعمل** (القرارُ القائم، ويبقى). **بل
	// تُخبِر**: حقلٌ يقول، والشاشةُ تقرؤه.
	//
	// **وحقلٌ يُضاف لا عقدٌ يُكسَر** — **وعميلٌ قديمٌ لا يقرؤه يبقى
	// يعمل كما كان**، والمحرّكُ يردّ الطلبَ عند الإنشاء كما يردّه اليوم.
	Serviceable bool `json:"serviceable"`

	// OutOfZone **خارجَ التغطية** — **وهو الحقلُ الذي يقرؤه العميلُ
	// المنشور.**
	//
	// ══════════════════════════════════════════════════════════════
	// **وعقدٌ يقرؤه العميلُ ولا يُرسله المحرّكُ عقدٌ ميّت**
	// ══════════════════════════════════════════════════════════════
	//
	// **وقِيس ٢٠٢٦-٠٩-١٣**: تطبيقُ الزبون يقرأ `out_of_zone` في
	// `Shop.kt:164`، **ويُعطّل زرَّ الإتمام عليه** (`CartScreen.kt:363`)
	// **ويعرض تحذيراً** (`:328`) — **والمحرّكُ لا يُرسله إطلاقاً.**
	//
	// **فالحقلُ `false` أبداً**: **التحذيرُ لا يُعرَض والزرُّ لا يُعطَّل**،
	// ويمضي الزبونُ إلى الإتمام ليُردّ بـ`out_of_zone` هناك.
	//
	// **وتجربةٌ مبنيّةٌ لا تعمل أسوأُ من تجربةٍ لم تُبنَ** — **فمن رآها
	// في الشيفرة حسبها تعمل.**
	//
	// **وهو أخصُّ من `Serviceable`**: **نقطةٌ لم تُحدَّد ليست «خارجَ
	// التغطية»** — فيبقى هذا `false` وذاك `false` بسببٍ آخر.
	OutOfZone bool `json:"out_of_zone"`

	// ServiceableReason **ولِمَ لا** — وفارغٌ يعني «يُوصَّل».
	//
	//	""            يُوصَّل
	//	"bad_point"   لم يُحدَّد الموضعُ بعد — **ليس رفضاً**
	//	"out_of_zone" خارجَ التغطية — **رفضٌ سيقع عند الإتمام**
	//
	// **والرمزُ رمزُ الخطأ نفسُه** — فتُترجمه الشاشةُ بخريطتها القائمة،
	// **ولا نصَّ ثانٍ يُكتب.**
	ServiceableReason string `json:"serviceable_reason,omitempty"`

	// ZoneClosed **مُغطّاةٌ جغرافيّاً ولا يُوصَّل إليها الآن** (`ZH`).
	//
	// **وهو غيرُ `OutOfZone` بقصد** — **وعنوانٌ في قلب الحيّ المخدوم
	// ليس خارجَ التغطية، والساعةُ هي المانع.** **ومن خلطهما أخبر
	// زبوناً أنّ المنصّةَ لا تصله أبداً وهي تصله كلَّ صباح.**
	ZoneClosed bool `json:"zone_closed"`

	// NextAvailableAt **متى يُقبَل طلبٌ إلى هذا العنوان** — RFC 3339.
	//
	// **وهو تقاطعُ المنصّةِ والمنطقة** — **لا موعدُ المنطقة وحدَها**:
	// **ومن قيل له «يعود التوصيل الثالثة» والمنصّةُ لا تستقبل حتّى
	// الخامسة عاد فوجد البابَ مغلقاً.**
	//
	// **وفارغٌ يعني «لا موعدَ معلوم»** — **ولا يُخترَع.**
	NextAvailableAt string `json:"next_available_at,omitempty"`

	// ══════════════════════════════════════════════════════════════
	// **والحالُ كلُّها في حقلٍ واحدٍ يقرؤه من يشاء** (`AV`، ٢٠٢٦-٠٩-١٤)
	// ══════════════════════════════════════════════════════════════
	//
	// **والحقولُ فوقَه تبقى كما هي حرفاً** — **وعميلٌ منشورٌ يقرؤها
	// يعمل كما كان.** **وهذا يُضاف ولا يُبدِّل.**
	//
	// **ويجمع ما كانت الشاشةُ تجمعه بنفسها**: وضعَ الإطلاق ودوامَ
	// المنصّة والجغرافيا الإداريّةَ والتغطيةَ ووقتَ المنطقة ودوامَ
	// المتجر — **وسببٌ واحدٌ يُعرَض، هو أعمُّ ما يمنع.**
	Availability *Availability `json:"availability,omitempty"`
	// Sources عددُ المطابخ، وسقفُها، وهل تجاوزته.
	Sources    int  `json:"sources"`
	MaxSources int  `json:"max_sources"`
	TooMany    bool `json:"too_many_sources"`
	// FarApart المصادرُ متباعدة — **وهو سببُ الرسم لا عددُها.**
	FarApart bool `json:"far_apart"`
}

// Quote يحسب ما سيدفعه الزبون **قبل أن يدفع** — ولا يُنشئ شيئاً.
//
// **ويُعيد التجاوزَ علَماً لا خطأً**: السلّةُ تعرض الحدَّ وتُعطّل زرَّ الدفع،
// **ورسالةُ خطأٍ على كلّ ضغطةِ حرفٍ في السلّة تُتعب ولا تُفيد.** والردُّ
// الصريح يبقى عند الإنشاء.
func (s *Service) Quote(ctx context.Context, items []ItemInput, lat, lng float64) (*QuoteResult, error) {
	out := &QuoteResult{MaxSources: s.maxSources(ctx, s.poolQ())}
	if len(items) == 0 {
		return out, nil
	}

	src, err := s.SourcesOf(ctx, s.db, items)
	if err != nil {
		return nil, err
	}
	out.Sources = len(src.IDs)
	out.FarApart = src.FarApart
	out.TooMany = out.Sources > out.MaxSources

	// **والتسعيرُ بالمعادلة نفسِها التي عند الإنشاء** — `priceItems`.
	//
	// **ولو حُسب هنا بحسبةٍ ثانية لَافترقتا يوماً**: يرى الزبونُ رقماً في
	// السلّة ويُحاسَب بغيره، **وهو أسوأُ ما يقع في شاشة دفع.**
	_, subtotal, err := s.priceItems(ctx, s.db, items)
	if err != nil {
		return nil, err
	}
	out.Subtotal = subtotal

	// **ونقطةٌ ليست نقطةً لا تُسأل عنها القاعدة** — **وتُقال باسمها.**
	if !ValidPoint(lat, lng) {
		out.BaseFee = 0
		out.Serviceable = false
		out.ServiceableReason = "bad_point"
	} else if z, err := s.DeliveryAt(ctx, s.db, lat, lng); err == nil {
		// **والرسمُ يبقى معروضاً ولو أُغلق الوقت** — **فالعنوانُ
		// مُغطّىً والرقمُ صحيح**، **وإخفاؤه يُوهم أنّ المنصّةَ لا تصله.**
		out.BaseFee = z.Fee
		out.Serviceable = true
		// **ثمّ وقتُ المنطقة** (`ZH`) — **بعد جغرافيتها لا قبلها**،
		// **وللمنطقة التي سُعِّرت للتوّ لا لنتيجة استعلامٍ ثانٍ.**
		if out.ServiceableReason == "" {
			s.quoteZoneTime(ctx, out, z.ZoneCharge)
		}
	} else if errors.Is(err, ErrOutOfZone) {
		// **خارجَ التغطية ليس خطأً في التسعيرة** — الرسمُ يبقى صفراً ويُردّ
		// الطلبُ عند الإنشاء بـ`out_of_zone`. **وسلّةٌ تنهار لأن الدبوسَ لم
		// يُوضع بعد سلّةٌ لا تُستعمل.**
		//
		// **لكنّها تُخبِر الآن** (٢٠٢٦-٠٩-١٣) — **فلا تُعلن سعراً لعنوانٍ
		// لن نُوصّل إليه ثمّ يُردّ عند الإتمام.**
		out.BaseFee = 0
		out.Serviceable = false
		out.OutOfZone = true
		out.ServiceableReason = "out_of_zone"
	} else if errors.Is(err, ErrCoverageUnavailable) {
		// **ولا إعدادَ تغطيةٍ صالحاً** — **حالُ إعدادٍ لا حكمٌ جغرافيّ**،
		// **ولا يُقال له «عنوانُك خارجَ التغطية» والعلّةُ في اللوحة.**
		out.BaseFee = 0
		out.Serviceable = false
		out.ServiceableReason = "coverage_unavailable"
	} else {
		// **وعطبٌ في القراءة ليس حكماً** — **ولا يُقال «يُوصَّل» لمن لم
		// يُسأل عنه أحد.**
		out.BaseFee = 0
		out.Serviceable = false
	}
	out.SourcesFee = s.extraSourceFee(ctx, src, out.BaseFee)
	out.DeliveryFee = out.BaseFee + out.SourcesFee
	out.Total = out.Subtotal + out.DeliveryFee
	return out, nil
}

// ZoneCharge منطقةُ التسليم ورسمُها — **مصدرُ الحقيقة الواحد.**
type ZoneCharge struct {
	ID          string
	Name        string
	DeliveryFee int64
	MinOrder    int64

	// HoursEnforced **أيسري جدولُ أوقات هذه المنطقة؟** (`ZH`).
	//
	// **ويُقرأ في الاستعلام الذي اختار المنطقة** — **لا بنداءٍ ثانٍ**:
	// **فالمنطقةُ التي تُسعَّر هي التي يُسأل عن وقتها**، **ونداءٌ ثانٍ
	// «أيُّ منطقةٍ تحوي النقطة» قد يقع على غيرها لو تداخلت الدوائر.**
	// **وهو عقدُ `ZH-34` بعينه**، **ولا رحلةَ زائدةٌ في مسار القبول.**
	HoursEnforced bool

	// DistanceM بعدُ الدبّوس عن مركز المنطقة بالمتر.
	//
	// **ويُقاس في الاستعلام نفسِه الذي اختار المنطقة** — لا في نداءٍ
	// ثانٍ: **الترتيبُ يحسبه أصلاً**، وقياسُه مرّةً أخرى بعده قد يقع على
	// منطقةٍ غيرِها لو تداخلت الدوائر.
	DistanceM float64

	// ZoneFee **أرخصُ أجرةِ منطقةٍ بين كلّ المناطق التي تغطّي الدبّوس** (قرارُ المالك ٢٠٢٦-١٢-٠٦) —
	// `delivery_zones.zone_fee` فوق الصفر وحدَها، وصفرٌ: لا منطقةَ لها أجرة. **ولا يُقرأ إلّا والمفتاحُ
	// مشتعل** (`zoneFeeOf`). ويُقاس في الاستعلام نفسِه الذي اختار المنطقة.
	ZoneFee int64
}

// ZoneAt المنطقةُ التي يقع فيها هذا الدبوس — **والمفتوحةُ منها حين تتداخل.**
//
// # لماذا في موضعٍ واحد
//
// كان الاستعلامُ مكتوباً مرّتين: في إنشاء الطلب وفي التسعيرة. **وهما يتّفقان
// اليومَ ويفترقان يوماً** — يُضاف شرطٌ في أحدهما (منطقةٌ تُغلق ليلاً، رسمٌ
// يتغيّر بالمسافة) فتقول السلّةُ رقماً ويُحاسَب الزبونُ بغيره. **ورقمٌ يظهر
// عند الدفع غيرَ الذي رآه في السلّة يُفقد الثقةَ بالتسعيرة كلِّها.**
//
// (ملاحظةُ المالك ٢٠٢٦-٠٨-٠٤: «قيمُ التوصيل يجب أن تأتي من مكانٍ واحدٍ بكلّ
// المشروع — من غير المعقول أن يكون هناك أكثرُ من مكانٍ لأجرة التوصيل».)
//
// **والرسمُ الكاملُ ليس هذا وحدَه**: يُضاف إليه رسمُ المصدر الإضافيّ
// (`extraSourceFee`) في الموضعين. **وهذه قاعدةُ المنطقة، تلك قاعدةُ التعدّد.**
func (s *Service) ZoneAt(ctx context.Context, q dbtx.Querier, lat, lng float64) (ZoneCharge, error) {
	var z ZoneCharge
	// ══════════════════════════════════════════════════════════════
	// **وكلُّ منطقةٍ تُقاس بشكلها هي** — `MAP-3`
	// ══════════════════════════════════════════════════════════════
	//
	// **الدائرةُ بـ`ST_DWithin` كما كانت حرفاً، والمضلَّعُ بـ`ST_Covers`.**
	//
	// **ومنطقةٌ دائريّةٌ تعمل اليومَ تبقى تعمل بحرفها** (البند ١٤):
	// **الشقُّ الأوّلُ من الشرط هو الاستعلامُ القديمُ بعينه**، ولا صفَّ
	// قائمٍ يمرّ بالشقّ الثاني — `shape` افتراضُه `radius`.
	//
	// **وعند التداخل تُقدَّم المفتوحةُ** (قرار المالك ٢٠٢٦-٠٩-٢٥): منطقةٌ
	// مغلقةٌ لا تحجب نقطةً تغطّيها منطقةٌ أخرى مفتوحة. **فتُجلَب كلُّ المناطق
	// المُغطِّية**، مرتَّبةً `sort_order` ثمّ الأقربَ مركزاً ثمّ `id` (ترتيبٌ
	// حاسمٌ لا لبسَ فيه)، **ويختار `effectiveZone` النافذةَ منها.**
	//
	// **والمسافةُ إلى المركز تبقى ترتيباً ثانويّاً** — والمضلَّعُ مركزُه
	// مركزُ ثقله، فيفوز الأقربُ عند تساوي `sort_order`.
	rows, qerr := q.Query(ctx, `
		SELECT id::text, name, delivery_fee, min_order, hours_enforced,
		       ST_Distance(center, ST_SetSRID(ST_MakePoint($2,$1),4326)::geography), zone_fee
		FROM delivery_zones
		WHERE active AND (
		        (shape = 'radius'
		           AND ST_DWithin(center, ST_SetSRID(ST_MakePoint($2,$1),4326)::geography, radius_m))
		     OR (shape = 'polygon' AND area IS NOT NULL
		           AND ST_Covers(area, ST_SetSRID(ST_MakePoint($2,$1),4326)::geography))
		      )
		ORDER BY sort_order,
		         ST_Distance(center, ST_SetSRID(ST_MakePoint($2,$1),4326)::geography),
		         id`, lat, lng)
	if qerr != nil {
		return z, qerr
	}
	var cands []ZoneCharge
	var cheapest int64
	for rows.Next() {
		var c ZoneCharge
		var fee int64
		if e := rows.Scan(&c.ID, &c.Name, &c.DeliveryFee, &c.MinOrder, &c.HoursEnforced, &c.DistanceM, &fee); e != nil {
			rows.Close()
			return z, e
		}
		if fee > 0 && (cheapest == 0 || fee < cheapest) {
			cheapest = fee
		}
		cands = append(cands, c)
	}
	rerr := rows.Err()
	rows.Close() // **يُغلَق قبل أيّ استعلامٍ ثانٍ على المُنفّذ نفسِه** (معاملةٌ بوصلةٍ واحدة).
	if rerr != nil {
		return z, rerr
	}
	if len(cands) == 0 {
		// ══════════════════════════════════════════════════════════════
		// **وجدولٌ فارغٌ ليس «لا نُوصّل إلى أحد»**
		// ══════════════════════════════════════════════════════════════
		//
		// (شكوى المالك ٢٠٢٦-٠٨-١٨: «التوصيلُ لا يجلب سعرَ التوصيل من
		//  لوحة الإدارة، تأكّد منه».)
		//
		// **وقِيس على الخادم**: `delivery.fee = 110` مضبوطةٌ في اللوحة،
		// **و`delivery_zones` صفرُ صفوف.** فيردّ `ZoneAt` «خارجَ
		// التغطية»، **وتضع التسعيرةُ الرسمَ صفراً بلا خطأ** — فيرى
		// الزبونُ «التوصيل ٠» ويظنّ أنّ اللوحةَ لا تصل إليه.
		//
		// # ولماذا تُفتح لا تُغلق
		//
		// **«لم تُرسم خريطةٌ بعد» حالُ إعدادٍ لا قرارُ سياسة.** ومنصّةٌ
		// تُقلَع فتردّ كلَّ طلبٍ بـ«خارج نطاق التوصيل» **تبدو معطوبةً
		// لا مضبوطة** — ولا شيءَ يقول أين الخلل.
		//
		// **ومن أراد أن يوقف التوصيل يُطفئ المنصّةَ أو يغلق الأقسام** —
		// **لا يمحو خريطتَه.**
		//
		// # والدوائرُ تحكم متى وُجدت
		//
		// **فمن رسم دائرةً واحدةً عاد الحدُّ يعمل** — وما خارجَها يُردّ
		// كما كان. **ولا يُفتح بابٌ إلّا في حال الجدولِ الفارغ وحدَها.**
		// **ومن منفّذ الوحدة لا من المَسبَح** — `XG-46`: **هذا الفرعُ
		// يقرّر قبولاً أو رفضاً وهو داخلَ معاملةِ الإنشاء**، **فوصلةٌ
		// ثانيةٌ هنا تُجمّد طلباً خارجَ التغطية حين يمتلئ المَسبَح.**
		// ══════════════════════════════════════════════════════════════
		// **ولا تغطيةَ صالحةً ليس «العالمُ كلُّه مُغطّى»** (٢٠٢٦-٠٩-١٣)
		// ══════════════════════════════════════════════════════════════
		//
		// **وكان الجدولُ الفارغُ يُقرأ بابًا مفتوحاً** (قرارُ المالك
		// ٢٠٢٦-٠٨-١٨): «لم تُرسم خريطةٌ بعد» حالُ إعدادٍ لا قرارُ سياسة،
		// **ومنصّةٌ تُقلَع فتردّ كلَّ طلبٍ تبدو معطوبةً لا مضبوطة.**
		//
		// **وهو غيرُ مقبولٍ لإطلاقٍ عامّ** (نقضُ المالك ٢٠٢٦-٠٩-١٣):
		// **إعدادُ تغطيةٍ غائبٌ أو مُطفأٌ أو معطوبٌ لا يفتح العالمَ
		// لقبولِ الطلبات.**
		//
		//	لا تغطيةَ صالحةً  ⇒  coverage_unavailable — **إعدادٌ غيرُ متاح**
		//	تغطيةٌ صالحةٌ وخارجَها ⇒  out_of_zone      — **حكمٌ جغرافيّ**
		//
		// **والحالان مفترقان في الرمز** — **فمن خلطهما أخبر زبوناً في
		// قلب المدينة أنّه خارجَ التغطية، والعلّةُ في اللوحة لا في
		// موضعه.**
		//
		// **و«صالحةٌ للاستعمال» تُقاس لا تُفترَض**: **دائرةٌ بلا مركزٍ
		// أو بنصفِ قطرٍ صفرٍ لا تُغطّي شيئاً**، **ومضلَّعٌ بهندسةٍ
		// معطوبةٍ كذلك** — **وصفٌّ فعّالٌ لا يُقرأ تغطيةً بمجرّد أنّه
		// فعّال.**
		//
		// **ومن المُنفّذ المُمرَّر لا من المَسبَح** — `XG-46`.
		ok, e := s.HasUsableCoverage(ctx, q)
		if e != nil {
			// **وعطبُ قراءةٍ ليس إذناً** — **ولا يُقبَل طلبٌ لأنّ
			// السؤالَ تعذّر.**
			return z, e
		}
		if ok {
			return z, ErrOutOfZone
		}
		return z, ErrCoverageUnavailable
	}
	z = s.effectiveZone(ctx, q, cands)
	z.ZoneFee = cheapest
	return z, nil
}

// effectiveZone **يختار منطقةَ التسليم النافذةَ من المناطق المتداخلة.**
//
// (قرار المالك ٢٠٢٦-٠٩-٢٥: نقطةٌ تغطّيها أكثرُ من منطقة ⇒ إن كانت واحدةٌ
//
//	مفتوحةً فالتوصيلُ متاح؛ منطقةٌ مغلقةٌ لا تحجب ما تفتحه أخرى.)
//
// # القاعدة
//
//	مفتوحةٌ واحدةٌ على الأقلّ ⇒ أوّلُ مفتوحةٍ بالترتيب (`sort_order`←الأقرب←`id`)
//	كلُّها مغلقة            ⇒ الأقربُ إلى إعادةِ الفتح — فيُعرَض أصدقُ موعدِ عودة
//	لا منطقةَ تُغطّي         ⇒ عولِج قبل الاستدعاء (`out_of_zone`/`coverage_unavailable`)
//
// **والفتحُ يُقاس بآلةِ الجداول نفسِها التي تحكم البوّابةَ** (`ZoneOpen`) —
// **فلا تنشقّ نسخةٌ ثانيةٌ من «متى تُفتح» عن التي تردّ الطلبَ** (`ZH-34`).
// **وبلا آلةٍ مركَّبةٍ لا مفهومَ للإغلاق** — تُعاد الأولى بالترتيب كما كان.
// **وعطبُ قراءةٍ ليس منعاً** — تُعدّ المنطقةُ مفتوحةً (كـ`requireZoneOpen`).
func (s *Service) effectiveZone(ctx context.Context, q dbtx.Querier, cands []ZoneCharge) ZoneCharge {
	if s.zoneHours == nil {
		return cands[0]
	}
	var closedRep *ZoneCharge
	var closedNext *time.Time
	for i := range cands {
		c := cands[i]
		if !c.HoursEnforced {
			return c // مفتوحةٌ دائماً — وأوّلُ مفتوحةٍ بالترتيب تفوز
		}
		open, nextAt, err := s.zoneHours.ZoneOpen(ctx, q, c.ID)
		if err != nil || open {
			return c
		}
		// مغلقةٌ — نحفظ الأقربَ إلى إعادةِ الفتح ممثِّلاً لحالِ «كلُّها مغلقة».
		if closedRep == nil ||
			(nextAt != nil && (closedNext == nil || nextAt.Before(*closedNext))) {
			cc := c
			closedRep = &cc
			closedNext = nextAt
		}
	}
	return *closedRep // لا مفتوحةَ — أقربُها إلى العودة
}

// HasUsableCoverage **أثمّةَ منطقةٌ فعّالةٌ تُغطّي شيئاً فعلاً؟**
//
// **وموضعٌ واحدٌ يقرؤه الجميع** — **ولا فحصُ صلاحيّةٍ ثانٍ في معالِج.**
//
//	دائرةٌ  ⇒ فعّالةٌ · بمركزٍ · بنصفِ قطرٍ أكبرَ من صفر
//	مضلَّعٌ ⇒ فعّالٌ · بهندسةٍ غيرِ فارغةٍ وصالحةٍ ومساحتُها فوقَ صفر
//
// **وشكلٌ مجهولٌ لا يُقرأ تغطيةً** — **والافتراضُ منعٌ هنا كما في
// التخويل.**
func (s *Service) HasUsableCoverage(ctx context.Context, q dbtx.Querier) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1 FROM delivery_zones
		   WHERE active AND (
		         (shape = 'radius'
		            AND center IS NOT NULL
		            AND coalesce(radius_m, 0) > 0)
		      OR (shape = 'polygon'
		            AND area IS NOT NULL
		            AND ST_IsValid(area::geometry)
		            AND ST_Area(area) > 0)
		   ))`).Scan(&ok)
	return ok, err
}

// DeliveryCharge أجرةُ التوصيل ومنطقتُها — **مصدرُ الحقيقة الواحد.**
type DeliveryCharge struct {
	ZoneCharge
	// Fee الأجرةُ النافذة — **رقمٌ مقطوعٌ من الإعدادات، لا من عمود المنطقة** — إلّا أجرةَ المنطقة
	// الجديدةَ حين يشتعل مفتاحُها (`ZoneFeeApplied`).
	Fee int64
	// ZoneFeeApplied **الأجرةُ أجرةُ منطقة التغطية** (`delivery.zone_fees_enabled`، ٢٠٢٦-١٢-٠٦).
	ZoneFeeApplied bool
}

// DeliveryAt أجرةُ التوصيل لهذا الدبّوس — **والمنطقةُ تغطيةٌ لا تسعير.**
//
// # لماذا في موضعٍ واحد
//
// الأجرةُ تُحسب مرّتين: في التسعيرة (قبل الطلب) وعند الإنشاء (لحظتَه).
// **ولو حُسبت بحسبتين لَقالت السلّةُ رقماً ويُحاسَب الزبونُ بغيره** — وهو
// أسوأُ ما يقع في شاشة دفع.
//
// (ملاحظةُ المالك ٢٠٢٦-٠٨-٠٤: «قيمُ التوصيل يجب أن تأتي من مكانٍ واحدٍ بكلّ
// المشروع».)
//
// # والدوائرُ تقول «إلى أين» لا «بكم»
//
// **حدُّ التغطية غيرُ الأجرة.** خارجَ الدوائر يُرفض الطلبُ بـ`out_of_zone`،
// **وداخلَها الأجرةُ واحدةٌ للجميع** — رقمٌ مقطوعٌ في الإعدادات.
//
// **وعمودُ `delivery_zones.delivery_fee` لم يعد يُقرأ**: بقي في القاعدة ولا
// يُعرض في الشاشة، **فلا حقلٌ يَعِد بأثرٍ لا يقع.**
func (s *Service) DeliveryAt(ctx context.Context, q dbtx.Querier, lat, lng float64) (DeliveryCharge, error) {
	var out DeliveryCharge
	z, err := s.ZoneAt(ctx, q, lat, lng)
	if err != nil {
		return out, err
	}
	out.ZoneCharge = z
	// **وأجرةُ المنطقة تسبق** حين يشتعل المفتاح ولها أجرة (قرارُ المالك ٢٠٢٦-١٢-٠٦) — `zone_fee.go`.
	if fee, ok := s.zoneFeeOf(ctx, q, z); ok {
		out.Fee, out.ZoneFeeApplied = fee, true
		return out, nil
	}
	out.Fee = pricing.DeliveryFeeAt(ctx, s.settings.On(q), z.DistanceM)
	return out, nil
}

// OrderMarginSQL هامشُ طلبٍ من لقطات بنوده — **معادلةٌ واحدةٌ لمن يقرؤها.**
//
// # لماذا تُصدَّر
//
// تحسبها التسويةُ لتقيّد نصيبَ المندوب، **وتحسبها شاشتُه لتعرضه.** ولو كُتبت
// مرّتين لَافترقتا يوماً — **فيرى المندوبُ رقماً ويُقيَّد له غيرُه**، وهي
// عائلةُ الخلل التي طاردناها في التوصيل والمخالفات وأقسام السوق.
//
// # ومن اللقطتين لا من `menu_items` اليوم
//
// **سعرُ البيع وسعرُ الشراء محفوظان في البند لحظةَ الطلب.** ولو قُرئا من
// القائمة اليومَ **لَتغيّر هامشُ طلبٍ مضى** كلَّما غُيّر سعرٌ أو هامش —
// فيُعاد حسابُ عمولةِ مندوبٍ قُبضت.
//
// `orderExpr` تعبيرٌ يعطي معرّفَ الطلب في السياق المحيط.
func OrderMarginSQL(orderExpr string) string {
	return `COALESCE((SELECT sum((oi.unit_price - oi.merchant_price) * oi.qty)
	                  FROM order_items oi WHERE oi.order_id = ` + orderExpr + `), 0)`
}
