// Package orders محرك الطلبات: الإنشاء بتسعير خادمي، آلة الحالات، والتسويات المالية.
package orders

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/servacode/rahalgo/backend/internal/cashbox"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/offers"
	"github.com/servacode/rahalgo/backend/internal/pricing"
	"github.com/servacode/rahalgo/backend/internal/settings"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// Publisher واجهة البث الحي — ينشر المحرك تحديثات الطلبات عبرها.
type Publisher interface {
	Publish(topic string, event any)
}

type noopPublisher struct{}

func (noopPublisher) Publish(string, any) {}

// Notifier واجهة الإشعارات المركزية — يستعملها المحرك ليُعلم أطراف الطلب بما يقع.
// تُحقن بعد الإنشاء لأن خدمة الإشعارات تُبنى في الخادم.
type Notifier interface {
	Notify(ctx context.Context, in notifications.Input)
	NotifyRoles(ctx context.Context, roles []string, in notifications.Input)
	// NotifyOps مكتب المنصة كاملاً — يستعمله الراصد للتصعيد الباقي
	NotifyOps(ctx context.Context, in notifications.Input)
	// NotifyCapsRoles **من يملك القدرةَ أو يحمل الدور** — مرّةً لكلّ شخص (تنبيهاتُ التعويض).
	NotifyCapsRoles(ctx context.Context, caps, roles []string, in notifications.Input)
	// NotifyOpsTx **نيّةُ إنذارٍ دائمةٌ في معاملةٍ مُمرَّرة** — `PF-07`.
	//
	// **ويُرجع عددَ من أُشعِروا** — **فلا يُوسَم ما لم يقع.**
	NotifyOpsTx(ctx context.Context, q dbtx.Querier, in notifications.Input) (int, error)
	// PublishToUsers بثٌّ **بعد التثبيت** — ولا يدخل معاملة.
	PublishToUsers(ctx context.Context, q dbtx.Querier, roles []string, in notifications.Input)
}

type Service struct {
	// zoneHours **آلةُ أوقات المناطق** — تُركَّب بـ`SetZoneHours`.
	zoneHours ZoneHours
	db        *pgxpool.Pool
	identity  *identity.Service
	wallet    *wallet.Service
	cashbox   *cashbox.Service
	pub       Publisher
	notify    Notifier
	logger    *slog.Logger
	// zoneFeeNotice **رسالةُ الزبون حين تصير أجرتُه أجرةَ منطقته** (٢٠٢٦-١٢-٠٦) — `SetZoneFeeNotice`.
	// `held`: **الطلبُ كان ينتظر الموقع** — أوّلُ مرّةٍ يسمع الزبونُ بالأجرة (٢٠٢٦-١٢-٠٩).
	zoneFeeNotice func(ctx context.Context, orderID string, fee int64, held bool)
	// offers الخصومُ السارية — **تُقرأ لحظةَ بناء الطلب.**
	//
	// **وواجهةٌ ضيّقةٌ لا حزمةٌ كاملة**: هذا المحرّكُ يسأل سؤالاً واحداً —
	// «أعلى هذا الصنف خصمٌ الآن ومن يتحمّله؟». **وحقنُ الحزمة كلِّها يفتح
	// باباً لقراءاتٍ لا تخصّه.**
	offers DiscountReader
	// router الخريطةُ — **تُسأل عن زمن الطريق وتُجمَّد إجابتُها.**
	router RouteReader
	// referrals مكافأةُ من دعا الزبونَ — **تُصرف عند أوّل طلبٍ يُسلَّم له.**
	referrals ReferralSettler
	// prizes **رصيدُ الجوائز** (قرارُ المالك ٢٠٢٦-١١-٢٣) — `prize_order.go`.
	prizes PrizeLedger
	// targets **مكافأةُ هدف الشهر** — تُدفع آليّاً عند بلوغه.
	//
	// **وواجهةٌ ضيّقةٌ لا حزمة**: محرّكُ الطلبات لا يعرف الحوافزَ ولا يحتاج،
	// **ودالّةٌ واحدةٌ تكسر الاتجاه بلا اعتمادٍ متبادل.**
	targets TargetGranter
	// settings قواعدُ العمل التي يملك المالك ضبطها من اللوحة.
	//
	// **اختيارية**: بلا حقنٍ يعمل المحرّك بسلوكه الافتراضي، فاختبارات التسويات
	// لا تحتاج مخزناً لتفحص حساباً. ومن يحتاجها يحقنها عند الإقلاع.
	settings *settings.Store
	// whatsapp **مُرسِلُ الواتساب** — لكود التسليم (`delivery_code.go`). واختياريّ.
	whatsapp TextSender
	// multiStop **بوّابةُ الطلب من عدّة متاجر** — يحقنها الخادم (`multistop_gate.go`).
	// **وبلا حقنٍ مغلقة**: متجرٌ واحدٌ في الطلب.
	multiStop MultiStopGate
}

// SetNotifier يحقن خدمة الإشعارات بعد بناء الخادم (لا إشعارات قبلها).
func (s *Service) SetNotifier(n Notifier) { s.notify = n }

// SetSettings يحقن مخزن الإعدادات (يُنادى مرّة عند الإقلاع).
// DiscountReader ما يحتاجه المحرّكُ من العروض — **سؤالٌ واحدٌ لا حزمةٌ كاملة.**
//
// **وحقنُ الحزمة كلِّها يفتح باباً لقراءاتٍ لا تخصّه** — والواجهةُ الضيّقةُ
// تقول ما يلزم بالضبط.
type DiscountReader interface {
	// LiveDiscount **بمنفّذٍ يُمرَّر** — `XG-46`.
	//
	// **وحدةُ إنشاءِ الطلب تمسك وصلتَها**، **فقارئٌ يفتح وصلةً ثانيةً
	// من داخلها يجمّد الطلبَ حين يمتلئ المَسبَح.**
	LiveDiscount(ctx context.Context, q dbtx.Querier, menuItemID string) (percent int, borneBy string)

	// LiveCut **الخصمُ بطريقتِه** — نسبةً أو مبلغاً ثابتاً
	// (قرارُ المالك ٢٠٢٦-٠٩-٣٠).
	//
	// **وهي التي يقرؤها بناءُ الطلب** — **و`LiveDiscount` تردّ صفراً
	// لعرضٍ بمبلغٍ ثابت**، فمن بنى بها طلباً خصم صفراً وأرى الزبونَ
	// سعراً مخفوضاً. **وتبقى في الواجهة لقارئيها القدامى.**
	LiveCut(ctx context.Context, q dbtx.Querier, menuItemID string) (
		percent *int, amount *int64, borneBy string)
}

// SetOffers يحقن قارئَ الخصوم — **يُنادى مرّةً عند الإقلاع.**
func (s *Service) SetOffers(r DiscountReader) { s.offers = r }

// ReferralSettler ما يحتاجه المحرّكُ من الدعوات — **فعلٌ واحد.**
type ReferralSettler interface {
	SettleFirstOrder(ctx context.Context, customerID, orderID, actorID string)
}

// SetReferrals يحقن مُصرِّفَ مكافآت الدعوة.
func (s *Service) SetReferrals(r ReferralSettler) { s.referrals = r }

// TargetGranter مَن يدفع مكافأةَ الهدف — **يردّ ما دُفع، وصفراً إن لم يُدفع.**
type TargetGranter interface {
	GrantTargetIfReached(ctx context.Context, userID, role string) int64
	// TargetTitle **عنوانُ البشارة بلفظ المرحلة** (قرارُ المالك ٢٠٢٦-١٠-١٥) — «أنجزت هدف
	// الشهر» عند آخر مرحلةٍ مضبوطةٍ وحدَها، وما قبلها «وصلت للمرحلة {n}».
	TargetTitle(ctx context.Context, userID, role string) string
}

// SetTargetGranter يُحقن مرّةً عند الإقلاع — **وبلاه لا تُدفع مكافأةٌ آليّة.**
func (s *Service) SetTargetGranter(g TargetGranter) { s.targets = g }

func (s *Service) SetSettings(st *settings.Store) { s.settings = st }

// on نسخةٌ من المحرّك تقرأ إعداداتِها من منفّذٍ بعينه — `XG-46`.
//
// **ووحدةُ إنشاءِ الطلب تمسك وصلةً واحدة**: **فكلُّ ما تقرؤه — جداولَ
// كان أو إعدادات — يمرّ بها.** **وإعدادٌ يُقرأ من المَسبَح داخلَ
// معاملةٍ يطلب وصلةً ثانيةً والأولى في يده.**
//
// **ولا نسخةَ ثانيةً من المنطق**: الحقولُ هي هي، **والمبدَّلُ من
// يُنفّذ القراءة.**
func (s *Service) on(q dbtx.Querier) *Service {
	u := *s
	u.settings = s.settings.On(q)
	return &u
}

func NewService(db *pgxpool.Pool, identitySvc *identity.Service, walletSvc *wallet.Service,
	cashboxSvc *cashbox.Service, pub Publisher, logger *slog.Logger) *Service {
	if pub == nil {
		pub = noopPublisher{}
	}
	return &Service{db: db, identity: identitySvc, wallet: walletSvc, cashbox: cashboxSvc, pub: pub, logger: logger}
}

// publishOrder يبثّ الطلبَ لكلّ غرفةٍ بحمولتها هي — `D20` · `D21` · `D23`.
//
// **وكان يبثّ الكائنَ الداخليَّ نفسَه** إلى المكتب والمتجر والسائق،
// **وإلى الزبون بعد محو ثلاثة حقول** — **والتنقيةُ الحقيقيّةُ في
// `internal/server` ولا تبلغها هذه الحزمة.**
//
// **فصارت الحمولةُ تُبنى بالسماح لكلّ طرف** (`ViewFor`) —
// **والغرفُ كما هي**: لم يُمَسّ من يصله الحدثُ، **بل ما يصله.**
func (s *Service) publishOrder(o *Order) {
	if o == nil {
		return
	}
	s.publishTo("ops", AudienceOps, o)

	// **والخاصُّ بلا متجر** — **فلا تُنادى غرفةٌ اسمُها `merchant:`
	// وحدَه**: لا مشتركَ لها، **وبثٌّ في غرفةٍ لا أحدَ فيها ضجيجٌ
	// يُقرأ في الجرد غرفةً قائمة.**
	// ══════════════════════════════════════════════════════════════════
	// **والطلبُ بعدّة محطّات: إشارةٌ بلا حمولةٍ لغرفة كلّ متجرٍ فيه** (C10)
	// ══════════════════════════════════════════════════════════════════
	//
	// **حمولةُ الطلب فيها بنودُ المتجرين ومالُ الطلب كلِّه** — ومتجرٌ لا يرى بضاعةَ
	// غيره ولا سعرَها. **فتُرسَل «تبدّل الطلب» وحدَها**، **والمتجرُ يعيد القراءةَ من
	// بابه** (`REST`) **فيأتيه قسمُه هو** (`ProjectForStores`). **وتصل غرفةَ من رُفض قسمُه
	// أيضاً** فيتبدّل سجلُّه. **وطلبُ المتجر الواحد كما كان.**
	if o.Stops > 1 {
		stores := o.partStores
		if len(stores) == 0 && o.MerchantID != "" {
			stores = []string{o.MerchantID}
		}
		for _, mid := range stores {
			s.pub.Publish("merchant:"+mid, map[string]any{"type": "order"})
		}
	} else if o.MerchantID != "" {
		s.publishTo("merchant:"+o.MerchantID, AudienceMerchant, o)
	}

	// **والزبونُ لا يعرف من أين تُشترى بضاعتُه** — وهو حكمُ العقد
	// نفسِه، **وصار في القائمة لا في محوٍ بعد البناء.**
	s.publishTo("customer:"+o.CustomerID, AudienceCustomer, o)

	// **والختمُ يصل حيّاً** (قرارُ المالك ٢٠٢٦-١١-٢٧) — مشغّلُ القاعدة يختم الطلبَ في معاملة
	// التسليم، **وهذا البثُّ بعد تثبيتها**: إشارةٌ بلا حمولة `loyalty` للزبون وللمتجر (أو متاجر
	// الطلب)، فيُعيد تطبيقُه قراءةَ بطاقته ويرى الختمَ الجديد بلا إعادةِ فتح.
	if o.Status == StDelivered {
		s.pub.Publish("customer:"+o.CustomerID, map[string]any{"type": "loyalty"})
		stores := o.partStores
		if len(stores) == 0 && o.MerchantID != "" {
			stores = []string{o.MerchantID}
		}
		for _, mid := range stores {
			s.pub.Publish("merchant:"+mid, map[string]any{"type": "loyalty"})
		}
	}

	// **والسائقُ الذي يحمل الطلب يعلم بما يجري فيه.**
	//
	// كان يُستثنى من البثّ كلِّه: تُسند إليه العملياتُ طلباً فلا يعلم حتى
	// يُحدّث الصفحة، وتُلغيه فيمضي إلى عنوانٍ لا طلبَ فيه.
	//
	// **وطلبٌ انتهى يصله بلا زبون** (قرارُ المالك ٢٠٢٦-١١-٠٥، البند ٢) — كان كلُّ تحديثٍ
	// بعد التسليم (استردادٌ أو تعويضٌ أو تعديلُ إدارة) يُبثّ بقائمته كاملةً، **فيصل عنوانُ
	// طلبٍ انتهى شاشتَه بعد أيّام.** **والإشارةُ نفسُها تبقى**: تطبيقُه يُعيد بها قائمتَه
	// فيختفي الطلب — **ولا يقرأ من الحمولة غيرَ نوعها.**
	if o.DriverID != nil && *o.DriverID != "" {
		if DriverFinished(o) {
			if v := DriverFinishedView(o); v != nil {
				s.pub.Publish("driver:"+*o.DriverID, map[string]any{"type": "order", "order": v})
			}
		} else {
			s.publishTo("driver:"+*o.DriverID, AudienceDriver, o)
		}
	}

	// **وإشارةٌ للطابور — بلا حمولة.**
	//
	// كان الطلبُ ينزل إلى الطابور ولا يعلم به أحد: تبقى شاشةُ السائق كما هي
	// حتى يُحدّثها بيده. **والطابورُ الذي لا يُرى حتى يُحدَّث ليس طابوراً حيّاً،
	// هو قائمةٌ يتذكّر أحدٌ أن ينظر إليها.**
	//
	// وتُرسَل عند الدخول وعند الخروج معاً: من أخذه واحدٌ يجب أن يختفي عن
	// شاشات الباقين، **وإلّا ضغطوا عليه فردَّهم «سبقك غيرُك»** — وهو ردٌّ صحيح
	// يُغني عنه عرضٌ صحيح.
	//
	// **ولا حمولةَ فيه فلا يُشكَّل** — **إشارةٌ تقول «تبدّل الطابور»
	// والسائقُ يقرؤه من بابه هو.**
	if queueAffecting(o.Status) {
		s.pub.Publish(topicDriverQueue, map[string]any{"type": "order"})

		// ══════════════════════════════════════════════════════════════
		// **ودفعٌ يصل الجيبَ المغلق — في نمط «للجميع» وحدَه**
		// ══════════════════════════════════════════════════════════════
		//
		// (البندُ الأوّل في قائمة المالك ٢٠٢٦-٠٨-١٢.)
		//
		// **وفي «بالدور» يُشعَر صاحبُ الدور وحدَه** من `OfferNext` — فلا
		// يُدفَع هنا: **إشعارُ الجميع بطلبٍ لا يستطيعونه إزعاجٌ محض**،
		// ومن أزعجَ سائقاً مرّتين أطفأ إشعاراتِه.
		//
		// **وعند النزول وحدَه لا عند الخروج**: `queueAffecting` تصدق
		// على الإلغاء والفشل أيضاً — **ومن دفع عليها كلِّها** أرنَّ
		// جوّالَ السائق حين اختفى الطلبُ لا حين ظهر.
		//
		// **وسياقٌ مستقلٌّ لا سياقُ الطلب**: هذه الدالّة تُنادى بعد
		// الإيداع، **والنداءُ الذي بدأها قد انتهى.** ومن ورّثها سياقَه
		// **ألغى الإشعارَ في اللحظة التي يُغلق فيها المتصفّحُ نافذتَه.**
		if o.Status == StDispatching && o.DriverID == nil {
			bg := context.Background()
			if s.AssignmentMode(bg) != "rotation" {
				s.notifyOffer(bg, o.ID, "")
			}
		}
	}
}

// publishTo يبثّ حمولةَ طرفٍ واحد — **ويسقط مغلقاً.**
//
// **وإن تعذّر بناءُ الحمولة لم يُبثَّ شيء** — **ولا يُرسَل العريضُ
// بديلاً**: **بثٌّ ناقصٌ يُصلَح بتحديثٍ، وتسريبٌ لا يُسحَب.**
func (s *Service) publishTo(topic string, a Audience, o *Order) {
	view := ViewFor(a, o)
	if view == nil {
		if s.logger != nil {
			s.logger.Error("البثّ: تعذّر بناءُ حمولةٍ آمنة — لم يُبثَّ شيء",
				"topic", topic, "audience", string(a))
		}
		return
	}
	s.pub.Publish(topic, map[string]any{"type": "order", "order": view})
}

// topicDriverQueue نسخةٌ محلّية من `realtime.TopicDriverQueue`.
//
// **حرفياً لا استيراداً**: هذه الحزمة تنشر عبر واجهة `Publisher` ولا تعرف من
// ينفّذها — واستيرادُ `realtime` هنا يربط محرّك الطلبات بتنفيذِ بثٍّ بعينه.
// (وهو ما تفعله `"ops"` و`"merchant:"` فوق أصلاً.)
//
// **والانحرافُ بينهما يُمسك باختبار** لا بالانتباه: `TestDriverQueueTopic`.
const topicDriverQueue = "drivers:queue"

// queueAffecting أيغيّر هذا الوضعُ ما يراه السائقون في الطابور؟
//
// **دخولٌ وخروج لا دخولٌ وحده**: `dispatching` تُدخله، والباقيةُ تُخرجه —
// أخذَه سائقٌ أو أُلغي أو رُفض أو فشل.
func queueAffecting(status string) bool {
	switch status {
	case StDispatching, StAssigned, StCancelled, StRejected, StFailed:
		return true
	}
	return false
}

// Create ينشئ طلباً كاملاً: تحقق المتجر، تسعير خادمي للأصناف والخيارات،
// منطقة التسليم ورسمها، كود الخصم، ثم الدفع (نقدي/محفظة/مختلط) — كله ذرّياً.
// Create ينشئ طلباً في معاملةٍ يملكها.
func (s *Service) Create(ctx context.Context, actorID string, actorRoles []string, in CreateInput, ip string) (*Order, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	o, after, err := s.CreateTx(ctx, tx, actorID, actorRoles, in, ip)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	after()
	return o, nil
}

// CreateTx كـ`Create` **في معاملةٍ مُمرَّرة** — `XG-33`.
//
// **ويُرجع ما يقع بعد التثبيت** — البثُّ والإشعار. **ولا يقعان داخلها**:
// **إشعارٌ خرج ثمّ ارتدّت المعاملةُ كذبٌ لا يُسحَب.**
func (s *Service) CreateTx(ctx context.Context, tx dbtx.Querier, actorID string, actorRoles []string, in CreateInput, ip string) (*Order, func(), error) {
	// **والمصدرُ يُستنتج من الأصناف لا يُرسَل.**
	//
	// الزبونُ لا يرى المتاجر ولا يعرف معرّفاتها — **يطلب أصنافاً ونحن نعرف من
	// أين نشتريها.** وطلبُ `merchant_id` منه يعني أن التطبيق يعرفه، **ومعرّفٌ
	// يعرفه التطبيقُ معرّفٌ يُقرأ من الشبكة** فيُفتح به اسمُ المتجر.
	//
	// **ويبقى مقبولاً إن أُرسل**: الطلبُ الهاتفيّ تكتبه العملياتُ وهي ترى
	// المتاجر، **وواجهةٌ تختفي فجأةً تُسقط شاشةً لم تُحدَّث بعد.**
	// **ونسخةٌ مربوطةٌ بمعاملة الوحدة** — `XG-46`: **كلُّ قراءةٍ تشارك
	// في تقرير هذا الطلب تمرّ بوصلته هو.**
	unit := s.on(tx)

	var sources *Sources
	if len(in.Items) > 0 {
		var err error
		if sources, err = unit.SourcesOf(ctx, tx, in.Items); err != nil {
			return nil, nil, err
		}
		// **والسقفُ يُفحص هنا لا في المتصفّح.**
		//
		// السلّةُ لا تعرف المصادر — أخفيناها عنها عمداً — **فلا تملك أن
		// تمنع.** والخادمُ يعرف، **وهو الموضعُ الذي لا يُلتفّ عليه.**
		//
		// **وبمنفّذ الوحدة** — `XG-46`: **وبوّابةُ نسخة السائق تُقرأ هنا أيضاً.**
		// **وخلطُ الجوائز بغيرها يُقال باسمه قبل السقف** — `prize_order.go`.
		if _, err := isPrizeCart(ctx, tx, sources.IDs); err != nil {
			return nil, nil, err
		}
		if len(sources.IDs) > unit.maxSources(ctx, tx) {
			return nil, nil, ErrTooManySources
		}
		// ══════════════════════════════════════════════════════════════
		// **والمتجرُ من الأصناف لا من العميل** — `CUST-DEF-003` (٢٠٢٦-٠٩-١٩)
		// ══════════════════════════════════════════════════════════════
		//
		// **كان معرّفٌ يُرسَل يُقبل كما هو** ويصير متجرَ الطلب: تُفحَص ساعاتُه،
		// وتُبنى عليه عمولةُ المندوب وعكسُها وعدُّ تفعيل المتجر والإشعارُ
		// والتوجيه. **فمن صاغ الطلبَ بيده اختار متجراً غريباً عن أصنافه** —
		// **حدُّ ثقةٍ مخروق.**
		//
		// **والمصادرُ تُشتقّ من صفوف `menu_items` الحقيقيّة** (`SourcesOf`) —
		// **فهي الحقيقةُ.** الفارغُ يُشتقّ منها، **والمُرسَلُ يجب أن يكون
		// أحدَها وإلّا رُفض** (`bad_merchant`) — **فلا يصير متجرُ الطلب أبداً
		// إلّا متجرَ أصنافه.** (والطلبُ القائمُ الوحيدُ لا يرسل المعرّفَ أصلاً،
		// والطلباتُ المكتوبةُ من العمليّات ترسل متجرَ أصنافها هو.)
		switch {
		case in.MerchantID == "":
			in.MerchantID = sources.IDs[0]
		case !sourceHas(sources.IDs, in.MerchantID):
			return nil, nil, ErrBadMerchant
		}
	}
	// **وطلبُ الجوائز يُعرف من أصنافه** — `prize_order.go`.
	prizeOrder := false
	if sources != nil {
		var err error
		if prizeOrder, err = isPrizeCart(ctx, tx, sources.IDs); err != nil {
			return nil, nil, err
		}
	}
	if prizeOrder && strings.TrimSpace(in.PromoCode) != "" {
		return nil, nil, ErrPrizeNoPromo
	}
	// **وكلُّ نقصٍ يُسمّى باسمه** — انظر `models.go`.
	if len(in.Items) == 0 {
		return nil, nil, ErrNoItems
	}
	if in.AddressText == "" {
		return nil, nil, ErrNoAddress
	}
	if in.MerchantID == "" {
		return nil, nil, ErrBadMerchant
	}
	// **ومعرّفُ المتجر يُتحقَّق منه قبل القاعدة** — انظر الشرحَ في sources.go.
	if _, err := uuid.Parse(in.MerchantID); err != nil {
		return nil, nil, ErrBadMerchant
	}
	// طريقتان لا ثلاث: نقداً عند الاستلام، أو من المحفظة كاملاً.
	//
	// أُلغي «المختلط» بقرار المالك: كان يدفع ما في المحفظة ويترك الباقي نقداً،
	// فيصير للطلب الواحد مصدرا دفعٍ ومسارا تسويةٍ ومسارا استرجاع — تعقيدٌ في
	// أخطر جزء من النظام مقابل راحةٍ لا يطلبها أحد.
	//
	// **وصار للمحفظة نطاقان** (قرارُ المالك ٢٠٢٦-١١-٠٩): «الكلّ» أو «التوصيل والباقي كاش» —
	// `wallet_scope`. **وما زال للطلب مصدرُ دفعٍ واحدٌ ومسارُ تسويةٍ واحد**: الحصّةُ تُخصم
	// عند الإنشاء، والباقي `cash_due` يقبضه الكابتن — **كطلبٍ عدّله المكتبُ تماماً.**
	// **وفي النموذج ٢ المحفظةُ تدفع التوصيلَ وحدَه** (قرارُ المالك ٢٠٢٦-١١-١٠، الدفعة B3):
	// `full` صريحاً يُردّ، **والتطبيقُ القديمُ الذي يرسل `wallet` بلا نطاق** يصير `delivery`
	// ويُخبَر الزبونُ بإشعار — الأجرةُ من المحفظة والبضاعةُ كاش للكابتن.
	moneyModel := s.newOrderMoneyModel(ctx, tx)
	walletMapped := false
	{
		legacyWallet := in.PaymentMethod == "wallet" && in.WalletScope == ""
		method, scope, err := normalizePayment(in.PaymentMethod, in.WalletScope)
		if err != nil {
			return nil, nil, err
		}
		// **و«الكل من المحفظة» رجع** (قرارُ المالك ٢٠٢٦-١١-٢٠) — والكابتنُ له «دين طلب» عالمنصّة
		// (`order_driver_debts.go`). **والتطبيقُ القديمُ بلا نطاقٍ يبقى «التوصيل بس»** كما كان.
		if moneyModel == MoneyModelGoodsOutside && scope == ScopeFull && legacyWallet {
			scope, walletMapped = ScopeDelivery, true
		}
		in.PaymentMethod, in.WalletScope = method, scope
		// **«شام كاش عند الاستلام»** (قرار المالك ٢٠٢٦-١١-٢٥) — بيمشي متل الكاش تماماً.
		if err := s.checkPayShamcash(ctx, unit.settings, scope, in.PayShamcash); err != nil {
			return nil, nil, err
		}
		// **والإكرامية للمحفظة بس** — شام كاش عند الاستلام متل الكاش.
		if in.PayShamcash && in.Tip != 0 {
			return nil, nil, ErrTipNotAllowed
		}
	}

	// الزبون: معرف مباشر أو رقم هاتف (طلب هاتفي — يُنشأ الحساب إن لزم)
	customerID := in.CustomerID
	if customerID == "" {
		if in.CustomerPhone == "" {
			return nil, nil, ErrBadItems
		}
		u, err := s.identity.EnsureUserWithRole(ctx, actorID, in.CustomerPhone, "customer", "", "", ip)
		if err != nil {
			return nil, nil, err
		}
		customerID = u.ID
	}

	// ══════════════════════════════════════════════════════════════════
	// **ومن رفض الاستلامَ يدفع مقدَّماً مدّةً**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٢٣.)
	//
	// **الطلبُ المرفوضُ يكلّف المنصّةَ ثمنَ البضاعة وتعويضَ السائق** —
	// **وقِيس: ٢٨٤ ل.س على طلبٍ من ٤١٠.** المتجرُ أخذ حقَّه لحظةَ
	// الاستلام، والسائقُ تعويضَه، **والطعامُ بيد المنصّة.**
	//
	// **ولا حظرَ حساب**: من رفض مرّةً قد يكون معذوراً — عنوانٌ خاطئٌ أو
	// ظرفٌ طارئ. **وحظرُ حسابه يفقده، والدفعُ المقدَّمُ يحمي المالَ
	// ويُبقيه زبوناً.** ومن دفع سلفاً لا يخسر أحدٌ إن لم يستلم.
	//
	// **ويُفحص هنا لا في الشاشة**: كلُّ من يعرف النقطةَ يتجاوز حارسَ
	// الشاشة، **وحارسٌ في واجهةٍ واحدةٍ يُلتفّ عليه من الأخرى.**
	if in.PaymentMethod == "cash" || in.WalletScope == ScopeDelivery {
		blocked, err := unit.cashBlocked(ctx, tx, customerID)
		if err != nil {
			return nil, nil, err
		}
		if blocked {
			return nil, nil, ErrCashBlocked
		}
	}

	// **المتجرُ يستقبل الآن — دوامُه لا حالتُه وحدَها.**
	//
	// كان الفحصُ «فعّالٌ وغيرُ مغلقٍ طارئاً» ولا ينظر في الدوام أصلاً. **فمن
	// فتح الصفحةَ قبل الإغلاق بدقيقة، أو تركها مفتوحةً ساعةً، يطلب من متجرٍ
	// مغلق** — فيصل الطلبُ ولا أحدَ يحضّره، ويبقى معلّقاً حتى تنتبه العمليات.
	//
	// **والشاشةُ كانت تعرف وتُخفيه**: `open_now` محسوبةٌ في كل صفحةٍ منذ
	// البداية، **ولا يفحصها إلّا العرض.** وحارسٌ في الشاشة وحدَها ليس حارساً:
	// كلُّ من يعرف النقطةَ يتجاوزه، **وكلُّ صفحةٍ قديمةٍ تتجاوزه بلا قصد.**
	var openNow bool
	openSQL := OpenNowSQL
	if prizeOrder {
		openSQL = PrizeOpenNowSQL
	}
	err := tx.QueryRow(ctx,
		`SELECT `+openSQL+` FROM merchants m WHERE m.id = $1`,
		in.MerchantID).Scan(&openNow)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	if !openNow {
		return nil, nil, ErrMerchantClosed
	}

	// ══════════════════════════════════════════════════════════════════
	// **وكلُّ متاجر الطلب مفتوحة — لا الأوّلُ وحدَه** (`G-13`، ٢٠٢٦-١١-٠٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **كان الفحصُ فوقُ على متجر الطلب وحدَه** — **فسلّةٌ فُتحت قبل إغلاق
	// المتجر الثاني (أو نداءٌ يُصاغ باليد) تُدخله مغلقاً**، فيصل الطلبُ ولا
	// أحدَ يحضّر قسمَه. **والسلّةُ كانت تعرف** (`closedSource`) **والإنشاءُ
	// لا يسأل.** **وبالنصّ نفسِه** (`OpenNowSQL`) — **وللطلب من متجرين فأكثر
	// وحدَه**: الطلبُ من متجرٍ واحدٍ فحصُه فوقُ، ومسارُه لا يتبدّل.
	stops := 1
	if sources != nil && len(sources.IDs) > 1 {
		stops = len(sources.IDs)
		var anyClosed bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (SELECT 1 FROM merchants m
			                WHERE m.id = ANY($1::uuid[]) AND NOT `+OpenNowSQL+`)`,
			sources.IDs).Scan(&anyClosed); err != nil {
			return nil, nil, err
		}
		if anyClosed {
			return nil, nil, ErrMerchantClosed
		}
	}

	// التسعير الخادمي للأصناف والخيارات (لقطة ثابتة)
	items, subtotal, err := unit.priceItems(ctx, tx, in.Items)
	if err != nil {
		return nil, nil, err
	}

	// **لا طلب قبل توثيق واتساب.**
	//
	// الرقمُ الوهميّ يعني سائقاً يقف أمام بابٍ لا أحد فيه، وطلباً نقدياً لا
	// يُقبض، ومتجراً حضّر بضاعةً لا تُستلَم. والخسارة تقع على ثلاثة أطراف لا
	// على من كتب الرقم.
	//
	// **والتحقق هنا لا في الواجهة وحدها**: الواجهة تُخفي الزرّ، والخادم يمنع
	// الفعل. ومن يستطيع أن ينادي النقطة مباشرةً لا يوقفه إخفاءُ زرّ.
	// **والمفتاحُ العامُّ يعلو مفتاحَ الدور** — (قرارُ المالك ٢٠٢٦-٠٨-١٣).
	if unit.settings != nil && unit.settings.RequireWhatsApp(ctx, "customers.require_whatsapp") {
		var verified bool
		if err := tx.QueryRow(ctx,
			`SELECT whatsapp_verified_at IS NOT NULL FROM users WHERE id = $1`,
			customerID).Scan(&verified); err != nil {
			return nil, nil, err
		}
		if !verified {
			return nil, nil, ErrWhatsAppRequired
		}
	}

	// ══════════════════════════════════════════════════════════════════
	// **وسقفُ ما بيده من طلباتٍ مفتوحة — حارسُ قبولٍ قائمٌ بنفسه**
	// ══════════════════════════════════════════════════════════════════
	//
	// # `D4` — وكان تحت شرط واتساب
	//
	// **كان هذا الحارسُ داخلَ `if RequireWhatsApp`** — **فإطفاءُ توثيق
	// واتساب يُطفئ سقفَ الطلبات معه.** **وقيس: السقفُ اثنان وواتساب
	// مطفأ ⇒ خمسةُ طلباتٍ مرّت كلُّها** (٢٠١×٥).
	//
	// **وهما حارسان لا حارس**: **توثيقُ الهوية شرطٌ اختياريٌّ يُشغّله
	// المالك**، **وسقفُ المفتوح ثابتُ قبولٍ لا يُساوم عليه إعدادُ
	// إشعارٍ ولا توثيق.**
	//
	// # ولماذا قفلٌ للزبون
	//
	// **العدُّ ثمّ الإدراج ليس ذرّيّاً**: **طلبان متزامنان يقرآن صفراً
	// فيمرّان.** **وقيس قبل الإصلاح: السقفُ واحدٌ ⇒ طلبان مفتوحان.**
	//
	// **والقفلُ على الزبون وحدَه** — **لا على الإنشاء كلِّه**: زبائنُ
	// شتّى يطلبون معاً كما كانوا، **ولا يُسلسَل من لا شأنَ له.**
	//
	// **وفضاءُ الاسم غيرُ فضاء السائق** (`driver-admit:` في `D24`) —
	// **فلا يزاحم قبولَ سائقٍ قفلُ زبون.**
	//
	// **ويُفكّ بالتثبيت أو بالنقض** (`xact`): **فسقوطُ الإنشاء بعده لا
	// يترك خانةً محجوزةً بلا طلب.**
	//
	// # وعلى المفتوح لا على ما مضى
	//
	// **زبونٌ طلب ألفَ مرّةٍ في سنةٍ لا يُمنع** — **ومن بين يديه سقفُه
	// يُسأل قبل الذي بعده.**
	if _, err := tx.Exec(ctx,
		`SELECT pg_advisory_xact_lock(hashtext($1))`,
		"customer-admit:"+customerID); err != nil {
		return nil, nil, err
	}
	if err := unit.checkOpenLimit(ctx, tx, customerID); err != nil {
		return nil, nil, err
	}

	// ══════════════════════════════════════════════════════════════════
	// **ونقطةٌ ليست نقطةً تُردّ برسالتها** (٢٠٢٦-٠٩-١٣)
	// ══════════════════════════════════════════════════════════════════
	//
	// **وفحصُ المدى كان مكتوباً في خمسة مواضع** — مدينةٌ وموضعُ سائقٍ
	// وحزمتُه ومسارُه — **ولا واحدٌ منها في إنشاء الطلب.**
	//
	// **وصفرٌ صفرٌ يمرّ فحصَ المدى** وهو نقطةٌ في خليج غينيا: **يُردّ
	// «خارج نطاق التوصيل» ولا يُقال له إنّ موضعَه لم يُحدَّد** — فيبحث
	// عن العلّة في التغطية وهي في دبّوسه.
	if !ValidPoint(in.Lat, in.Lng) {
		return nil, nil, ErrBadPoint
	}

	// **سلطةُ الجغرافيا الإداريّة قبل التغطية** (Batch 3a) — بترتيب سُلّم
	// الإتاحة (§٤ قبل §٥-٦): محافظةٌ/مدينةٌ مُطفأةٌ تردّ الطلبَ خادميّاً ولو
	// بقيت المنطقةُ الابنةُ نشطةً. `classifyPlace` عينُها التي تقرؤها الإتاحة.
	if err := unit.requirePlaceLaunched(ctx, tx, in.Lat, in.Lng); err != nil {
		return nil, nil, err
	}

	// منطقة التسليم من الدبوس — **من مصدرٍ واحدٍ لا استعلامين.**
	zone, err := unit.DeliveryAt(ctx, tx, in.Lat, in.Lng)
	if errors.Is(err, ErrOutOfZone) {
		return nil, nil, ErrOutOfZone
	}
	if err != nil {
		return nil, nil, err
	}
	// **ووقتُ المنطقة بعد جغرافيتها** (`ZH`) — **والمنطقةُ هي التي
	// سُعِّرت للتوّ، لا نتيجةُ استعلامٍ ثانٍ** (`ZH-34`).
	if err := unit.requireZoneOpen(ctx, tx, zone.ZoneCharge); err != nil {
		return nil, nil, err
	}
	// ══════════════════════════════════════════════════════════════════
	// **و«لا منطقةَ» تُكتب فراغاً — لا نصّاً فارغاً**
	// ══════════════════════════════════════════════════════════════════
	//
	// (`ZONE-000`، بأمر المالك ٢٠٢٦-٠٨-٢٠.)
	//
	// **الحالتان مفترقتان في `ZoneAt` منذ البداية:**
	//
	//	لا دوائرَ في النظام أصلاً   ←  بابٌ مفتوح، منطقةٌ صفريّةٌ بلا معرّف
	//	دوائرُ موجودةٌ والدبّوسُ خارجَها  ←  `ErrOutOfZone` فوقُ
	//
	// **والعطبُ كان في التمثيل لا في القرار**: البابُ المفتوحُ يُعطي
	// `ID == ""`، **فيُدفع نصٌّ فارغٌ في عمودِ `uuid`** — فيردّ بوستغرس
	// `22P02`، **ويحوّله `respondErr` إلى ٤٠٤ «غير موجود».**
	//
	// **فتركيبٌ جديدٌ — أو مدينةٌ فُعّلت ولم تُرسم دائرتُها بعد — يردّ كلَّ
	// طلبٍ برسالةٍ لا تصف ما وقع.**
	//
	// **والعمودُ يقبل الفراغَ منذ إنشائه** (`orders.zone_id uuid NULL`)،
	// **والقراءةُ آمنةٌ أصلاً**: `ZoneID *string` في العقد، و`LEFT JOIN`
	// في الاستعلام. **فلا هجرةَ ولا تبديلَ عقد** — سطرُ كتابةٍ واحد.
	var zoneID *string
	if zone.ID != "" {
		zoneID = &zone.ID
	}
	// **والأجرةُ النافذةُ لا أجرةُ المنطقة** — النمطُ قد يكون مقطوعاً أو مسافيّاً.
	deliveryFee, minOrder := zone.Fee, zone.MinOrder
	// **لا حدّ أدنى للطلب في هذه المنصة** (قرار المالك، ٢٠٢٦-٠٨-٠١).
	//
	// رسمُ التوصيل يُؤخذ كاملاً من الزبون مهما كانت قيمة طلبه، فالمنصة لا تخسر
	// على الطلب الصغير ولا شأن لها بقيمته. والمنصات التي تفرض حدّاً أدنى إنما
	// تفرضه لأنها تُموّل جزءاً من التوصيل — وهذه لا تفعل.
	//
	// وكان قبل الإلغاء يُفرض **الأعلى** بين حدّ المنطقة وحدّ المتجر بينما تعرض
	// السلّة حدّ المنطقة وحده: فطلبٌ يتجاوز ما رآه صاحبُه يرسب في ما لم يره،
	// ورسالةُ الرفض تنسبه إلى المنطقة وهي قد قبلته. **حدٌّ خفيّ أسوأ من حدٍّ عالٍ.**
	_ = minOrder

	// **ورسمُ المصدر الإضافيّ — مجّانيٌّ حين لا يكلّف، محسوبٌ حين يكلّف.**
	//
	// وقفةٌ زائدةٌ بدقيقتين لا تكلّف شيئاً يُذكر، **ورسمٌ يُؤخذ بلا تكلفةٍ رسمٌ
	// يُشعر الزبونَ أنه يُعاقَب على اختياره.**
	//
	// **ويُضاف قبل الخصم**: كودٌ يُصفّر التوصيلَ يُصفّره كلَّه — **وأن يبقى
	// جزءٌ منه بعد «توصيلٌ مجّانيّ» وعدٌ يُخلَف.**
	// **ويُحفظ وحدَه مع الطلب** (`sources_fee`، ٢٠٢٦-١٠-١٥) — فإن خرج متجرٌ كاملٌ
	// بصنفٍ غير متوفّر عُرف ما يُطرح من الأجرة (`item_unavailable.go`).
	sourcesFee := unit.extraSourceFee(ctx, sources, deliveryFee)
	deliveryFee += sourcesFee

	// ══════════════════════════════════════════════════════════════
	// **أجرُ السائقِ الأساسُ — قبل أيّ عرضٍ يُصفّر ما يدفعه الزبون** (٢٠٢٦-٠٩-٢٧)
	// ══════════════════════════════════════════════════════════════
	//
	// **عرضُ «توصيلٌ مجّانيّ» يُصفّر `deliveryFee`** (دفعُ الزبون) في
	// `validatePromo` أدناه، **والسائقُ يأخذ هذا الأساسَ لا الصفرَ** — قرارُ
	// المالك: **العرضُ مموَّلٌ من المنصّة**، والفرقُ يخرج من الخزينة بالحساب
	// الفرقيّ تلقائيّاً. فيُلتقَط هنا قبل الخصم، ويُثبَّت مع الطلب (`driver_fee`).
	//
	// **وحصّةُ المنصّة من الأجرة تُقتطع منه** (قرارُ المالك ٢٠٢٦-١٠-٠٤، الإعدادات
	// البند ١): **نسبةٌ واحدةٌ لكلّ الأنواع** — كان العاديُّ لا يقرؤها أبداً.
	// **وتُلقَط على الطلب** (`snap_platform_delivery_percent`) فلا يمسّ رفعُها
	// غداً طلبَ اليوم. **وافتراضُها صفر** — فلا يتبدّل شيءٌ حتّى تُضبط.
	platformPct, platformFixed := unit.platformShare(ctx, tx, ShareStandard)
	driverFee := DriverFeeWithShare(deliveryFee, platformPct, platformFixed)

	// الإنشاء الذرّي

	// **كودُ الخصم يُفحص داخل المعاملة لا قبلها.**
	//
	// # الثغرةُ التي أُغلقت
	//
	// كان يُفحص على `s.db` **قبل أن تبدأ المعاملة**، ويُدرج القيدُ داخلها.
	// **فطلبان يصلان معاً يقرآن كلاهما «لم يُستعمل بعد»** ثمّ يُدرجان —
	// والفهرسُ الفريدُ على `(promo_id, order_id)` **لا يمنعهما لأنّ رقمَي
	// الطلبين مختلفان.**
	//
	// **وأُثبتت حيّاً**: كودُ «مرّةٌ لكلّ زبون» صُرف مرّتين بطلبين متزامنين.
	// **ولا تحتاج مهارة**: زرّان يُضغطان معاً، أو شبكةٌ بطيئةٌ تُعيد الإرسال.
	//
	// # ولماذا قفلُ الصفّ لا فهرسٌ فريد
	//
	// **الفهرسُ الفريدُ على `(promo_id, user_id)` يكسر ما يجوز**: كودٌ بلا
	// `once_per_user` يُستعمل مرّاتٍ بحقّ. **والقفلُ يخدم القاعدتين معاً** —
	// `once_per_user` و`max_uses` — لأنّه يُسلسل من يقرأ العدّاد.
	var promoID *string
	var discount int64
	// deliveryWaived **ما أُعفي منه الزبون بكود «توصيل مجاني»** — سطرٌ لحاله
	// في الأرباح (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٦): يُكتب مع الطلب فيُقرأ.
	var deliveryWaived int64
	promoCode := strings.TrimSpace(strings.ToUpper(in.PromoCode))
	if promoCode != "" {
		feeBefore := deliveryFee
		promoID, discount, err = s.validatePromo(ctx, tx, promoCode, customerID, subtotal, &deliveryFee)
		if err != nil {
			return nil, nil, err
		}
		if feeBefore > deliveryFee {
			deliveryWaived = feeBefore - deliveryFee
		}
	}
	// **والتوصيلُ المجانيّ بعرضه** (قرارُ المالك ٢٠٢٦-١٠-٢٣) — بعد الكود، على ما بقي
	// من الأجرة. والسائقُ أخذ أجرَه أعلاه (`driverFee`)، والخزينةُ تتحمّل المعفى.
	// **وطلبُ الجوائز لا يستهلك حقَّ العرض** — توصيلُه على المنصّة أصلاً.
	var free freeOffer
	if !prizeOrder {
		free, err = s.freeDeliveryOffer(ctx, tx, FreeKindStandard, customerClaimant(ctx, tx, customerID),
			customerCard(customerID), deliveryFee, true)
		if err != nil {
			return nil, nil, err
		}
	}
	deliveryFee -= free.waive
	deliveryWaived += free.waive

	// ══════════════════════════════════════════════════════════════
	// **وطلبُ الجوائز: التوصيلُ على المنصّة والرصيدُ أوّلاً** — `prize_order.go`
	// ══════════════════════════════════════════════════════════════
	//
	// **والكابتنُ بأجره كاملاً** — `driverFee` أُخذ أعلاه قبل كلّ إعفاء، **والمعفى في
	// `promo_delivery_waived`** كعرض التوصيل المجانيّ. **والرصيدُ يُقرأ مقفولاً** تحت قفل
	// `customer-admit:` — ويُصرف بعد إدراج الطلب في المعاملة نفسِها.
	var prizeDiscount int64
	if prizeOrder {
		deliveryWaived += deliveryFee
		deliveryFee = 0
		if s.prizes == nil {
			return nil, nil, ErrPrizeNoBalance
		}
		bal, err := s.prizes.LockedBalanceTx(ctx, tx, customerID)
		if err != nil {
			return nil, nil, err
		}
		if bal <= 0 {
			return nil, nil, ErrPrizeNoBalance
		}
		prizeDiscount = min64(bal, subtotal-discount)
		discount += prizeDiscount
	}

	total := subtotal - discount + deliveryFee
	if total < 0 {
		total = 0
	}

	// توزيع الدفع
	// **والحصّةُ من الدالّة الواحدة** (`WalletPortion`) — الكلّ أو أجرةُ التوصيل المدفوعة.
	walletPaid := WalletPortion(in.WalletScope, total, deliveryFee)
	cashDue := total - walletPaid

	// ══════════════════════════════════════════════════════════════
	// **وسقفُ النقد غيرِ المسدَّدِ بذمّة الزبون** — `COD`
	// ══════════════════════════════════════════════════════════════
	//
	// **تحت قفل `customer-admit:` المعقودِ آنفاً** — فطلبان نقديّان
	// متزامنان لا يقرآن المتّسعَ نفسَه فيعبرانه معاً. **والطلبُ لم يُدرَج
	// بعد** فلا شيءَ يُستثنى من المجموع، **وقبل أيِّ كتابةٍ** فالردُّ لا
	// يخلّف طلباً ولا قيداً.
	if cashDue > 0 {
		if err := unit.checkCODLimit(ctx, tx, customerID, "", cashDue); err != nil {
			return nil, nil, err
		}
	}

	// ══════════════════════════════════════════════════════════════
	// **ولقطةُ الاقتصاد تُكتب مع الطلب لا بعده** — `XQ-2`
	// ══════════════════════════════════════════════════════════════
	//
	// **وحالان محرَّمتان**: **طلبٌ بلا لقطة** يُسوّى باقتصادٍ لم
	// يُوافَق عليه يومَ البيع · **ولقطةٌ بلا طلب.**
	//
	// **والأربعُ تُقرأ مرّةً واحدةً قبل الكتابة** — **فلا تخرج لقطةٌ
	// نصفُها من عقدٍ ونصفُها من آخر.**
	snap, err := unit.snapshotNow(ctx, tx)
	if err != nil {
		return nil, nil, err
	}

	// **وعددُ المحطّات يُكتب مع الطلب** (`stops`، هجرة ٠٥٠٢) — ١ للطلب من متجرٍ واحد.
	var orderID string
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (customer_id, merchant_id, address_text, dropoff, zone_id,
			payment_method, subtotal, delivery_fee, discount, total, wallet_paid, cash_due,
			promo_code, notes, created_by,
			snap_merchant_commission_percent, snap_rep_commission_percent,
			snap_commission_source, snap_activation_orders, driver_fee,
			promo_delivery_waived, snap_platform_delivery_percent, snap_platform_delivery_fixed,
			sources_fee, stops, money_model, wallet_scope, prize_discount, prize_order)
		VALUES ($1, $2, $3, ST_SetSRID(ST_MakePoint($5,$4),4326)::geography, $6,
			$7, $8, $9, $10, $11, $12, $13, NULLIF($14,''), $15, $16,
			$17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30)
		RETURNING id`,
		customerID, in.MerchantID, in.AddressText, in.Lat, in.Lng, zoneID,
		in.PaymentMethod, subtotal, deliveryFee, discount, total, walletPaid, cashDue,
		promoCode, in.Notes, actorID,
		snap.MerchantCommission, snap.RepCommissionPercent,
		snap.CommissionSource, snap.ActivationOrders, driverFee,
		deliveryWaived, platformPct, platformFixed, sourcesFee, stops,
		moneyModel, in.WalletScope, prizeDiscount, prizeOrder).Scan(&orderID)
	if err != nil {
		return nil, nil, err
	}
	if in.PayShamcash {
		if _, err := tx.Exec(ctx, `UPDATE orders SET pay_shamcash = true WHERE id = $1`, orderID); err != nil {
			return nil, nil, err
		}
	}
	if err := free.claim(ctx, tx, orderID, FreeKindStandard); err != nil {
		return nil, nil, err
	}
	if prizeDiscount > 0 {
		if err := s.prizes.SpendTx(ctx, tx, customerID, orderID, prizeDiscount); err != nil {
			return nil, nil, err
		}
	}

	// ══════════════════════════════════════════════════════════════
	// **ولقطةُ طريقةِ تسويةِ كلّ مصدرٍ تُثبَّت تحت قفل صفِّ المتجر** — البند ٥.
	// ══════════════════════════════════════════════════════════════
	//
	// **تغييرُ الأدمنِ للطريقة وإنشاءُ الطلب يتسلسلان على صفِّ المتجر**: إمّا رأى
	// الطلبُ القديمةَ (سبق القفلَ) أو الجديدةَ (سبق التغييرُ) — لا فراغَ ولا خلطَ
	// لمصدرٍ واحد. **والقفلُ لكلّ معرّفٍ على حدةٍ بترتيبٍ مرتَّبٍ** يمنع التشابكَ
	// بين طلبين متزامنين على مصادرَ متقاطعة.
	//
	// ══════════════════════════════════════════════════════════════
	// **و`FOR SHARE` لا `FOR UPDATE` — لأنّ الحصريَّ هنا ترقيةُ قفل**
	// ══════════════════════════════════════════════════════════════
	//
	// **إدراجُ الطلب قبله** (`INSERT INTO orders`، أعلاه) **يأخذ
	// `FOR KEY SHARE` على صفِّ المتجر ضمنيّاً** — يفرضه
	// `orders_merchant_id_fkey`. **فطلبُ `FOR UPDATE` بعده ترقيةٌ من
	// مشتركٍ إلى حصريٍّ على الصفِّ نفسِه.**
	//
	// **وزبونان يُنشئان طلبَين على متجرٍ واحدٍ معاً**: كلٌّ يحمل
	// `KEY SHARE` وينتظر `UPDATE` الذي يحجبه الآخر — **حلقةٌ مقفلة**،
	// فيُردّ أحدهما بخمسمئة ولا طلبَ له. (قِيس ٢٠٢٦-٠٩-٣٠: `D4-T10`،
	// و`deadlock detected` في سجلّ المحرّك، وعمليّتان على النداء نفسِه
	// والصفِّ نفسِه في سجلّ بوستغرس.)
	//
	// **و`FOR SHARE` يحسمها بلا تنازل**:
	//
	//	متوافقٌ مع `FOR KEY SHARE`  ⇒ لا ترقيةَ، فلا حلقة
	//	متوافقٌ مع `FOR SHARE`      ⇒ **طلبان متزامنان لا يتسلسلان**
	//	متعارضٌ مع `FOR UPDATE`     ⇒ **والتسلسلُ مع المُبدِّل باقٍ** كما
	//	                              نصّ البندُ ٥ — `SetSettlementMethod`
	//	                              يأخذ `FOR UPDATE` فينتظر أو يُنتظَر
	//
	// **ونقلُ القراءةِ قبل الإدراج مرفوض**: يحفظ الحصريَّ بلا ترقيةٍ
	// **لكنّه يُسلسل كلَّ إنشاءِ طلبٍ على المتجر طولَ المعاملة** — وهو
	// عينُ ما يمنعه `D4`.
	settleMethod := map[string]string{}
	{
		seen := map[string]bool{}
		ids := make([]string, 0, len(items))
		for _, it := range items {
			mid := it.MerchantID
			if mid == "" {
				mid = in.MerchantID
			}
			if !seen[mid] {
				seen[mid] = true
				ids = append(ids, mid)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			var method string
			if err := tx.QueryRow(ctx,
				`SELECT settlement_method FROM merchants WHERE id = $1 FOR SHARE`, id).
				Scan(&method); err != nil {
				return nil, nil, err
			}
			settleMethod[id] = method
		}
	}

	// ══════════════════════════════════════════════════════════════════
	// **وصفٌّ لكلّ متجرٍ في الطلب من متجرين فأكثر** — `parts.go` (٢٠٢٦-١١-٠٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **وبعد قفل صفوف المتاجر أعلاه لا قبله**: مفتاحُ القسم الأجنبيُّ يطلب
	// `FOR KEY SHARE` على صفٍّ نحمل عليه `FOR SHARE` أصلاً — **فلا انتظارَ
	// جديدٌ ولا ترتيبُ أقفالٍ ثانٍ.** **والطلبُ من متجرٍ واحدٍ لا يمرّ هنا.**
	if stops > 1 {
		if err := insertPartsTx(ctx, tx, orderID, in.MerchantID, sources.IDs); err != nil {
			return nil, nil, err
		}
	}

	for _, it := range items {
		mid := it.MerchantID
		if mid == "" {
			mid = in.MerchantID
		}
		method := settleMethod[mid]
		if method == "" {
			method = "cash"
		}
		var lineID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO order_items (order_id, menu_item_id, name, unit_price,
			                         merchant_price, merchant_id, qty, note, options,
			                         merchant_settlement_method, offer_cut, offer_borne_by,
			                         image_media_id)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NULLIF($12,''), $13::uuid)
			RETURNING id`,
			orderID, it.MenuItemID, it.Name, it.UnitPrice, it.MerchantPrice,
			it.MerchantID, it.Qty, it.Note,
			marshalOptions(it.Options), method, it.OfferCut, it.OfferBorneBy,
			it.ImageMediaID).Scan(&lineID); err != nil {
			return nil, nil, err
		}
		// **ومشروباتُه بنودٌ بعده** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — بمتجره وطريقةِ تسويته.
		for _, d := range it.drinks {
			if _, err := tx.Exec(ctx, `
				INSERT INTO order_items (order_id, name, unit_price, merchant_price, merchant_id,
				                         qty, options, merchant_settlement_method,
				                         drink_for, drink_option_id)
				VALUES ($1, $2, $3, $4, $5, $6, '[]', $7, $8, $9)`,
				orderID, d.Name, d.UnitPrice, d.MerchantPrice, d.MerchantID, d.Qty,
				method, lineID, d.DrinkOptionID); err != nil {
				return nil, nil, err
			}
		}
	}

	if promoID != nil {
		// **وبصمةُ الرقم مع الاستعمال** — «مرّةً لكلّ مستخدم» بالرقم لا بالحساب
		// (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣).
		if _, err := tx.Exec(ctx, `
			INSERT INTO promo_redemptions (promo_id, order_id, user_id, phone_hash)
			VALUES ($1, $2, $3, phone_hash_of($3::uuid))`,
			*promoID, orderID, customerID); err != nil {
			return nil, nil, err
		}
		if _, err := tx.Exec(ctx,
			`UPDATE promo_codes SET used_count = used_count + 1 WHERE id = $1`, *promoID); err != nil {
			return nil, nil, err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO order_events (order_id, from_status, to_status, actor_id, note)
		VALUES ($1, '', 'pending', $2, '')`, orderID, actorID); err != nil {
		return nil, nil, err
	}

	// خصم المحفظة **داخل معاملة الإنشاء** لا بعدها.
	//
	// كان الخصم يقع بعد `Commit`: فإن فشل (رصيد تغيّر لحظياً) يُلغى الطلب بقيد
	// تعويضي. والنتيجة طلبٌ ملغى يبقى في سجل الزبون وفي عدّاد المتجر وفي مقياس
	// «الملغي» عند المندوب — عن طلبٍ **لم يوجد تجارياً قط**. وإن فشل التعويض
	// نفسه بقي الطلب معلّقاً بلا دفع.
	//
	// وهو نفس خلل R-02 من بابٍ آخر: مالٌ خارج المعاملة يحتاج تعويضاً بدل أن
	// يتراجع معها. والعلاج نفسه: `ApplyTx` على معاملة الإنشاء — يفشل الخصم
	// فيتراجع الطلب كلّه، ولا يبقى أثر لطلبٍ لم يُدفع.
	if walletPaid > 0 {
		if _, err := s.wallet.ApplyTx(ctx, tx, customerID, -walletPaid, "order_payment",
			// **بلا ملاحظة.**
			//
			// كانت `دفع طلب #1d448c90` — **ثمانيةُ أحرفٍ من معرّفٍ داخليّ** لا
			// يعرفها صاحبُ المحفظة ولا يجدها في شيء. ورقمُ الطلب لم يكن قد
			// وُلد بعد في هذه اللحظة (يُولّده الإدراج)، **فكُتب ما هو متاحٌ لا
			// ما هو مفيد.**
			//
			// والمرجعُ (`ref`) يحمل معرّفَ الطلب، وكشفُ الحساب يترجمه إلى رقمه
			// المقروء بضمّه إلى الجدول. **فالملاحظةُ هنا تكرارٌ لعنوان الحركة
			// بلفظٍ أسوأ** — وحذفُها يُظهر الرقمَ الصحيح مكانها.
			orderID, "", &actorID); err != nil {
			return nil, nil, err
		}
	}

	// **إكراميةُ الكابتن** (`tip.go`) — بعد خصم الحصّة، فالمتاحُ يُسأل عن الاتنين معاً.
	// **والزبونُ بنفسه وحدَه** — الطلبُ الهاتفيُّ من المكتب ما بيحطّ إكرامية عن حدا.
	if in.Tip != 0 {
		if actorID != customerID {
			return nil, nil, ErrTipNotAllowed
		}
		if err := s.setTipTx(ctx, tx, orderID, customerID, in.Tip); err != nil {
			return nil, nil, err
		}
	}

	// **ويُقرأ بالمعاملة** — **وطلبٌ أُنشئ فيها لا يراه المَسبَح.**
	created, err := unit.getByID(ctx, tx, orderID)
	if err != nil {
		return nil, nil, err
	}
	return created, func() {
		s.publishOrder(created)
		s.notifyCreated(ctx, created)
		if walletMapped {
			s.notifyWalletMapped(ctx, created)
		}
	}, nil
}

// priceItems يجلب الأسعار الحقيقية من القائمة ويتحقق من الخيارات وقيود المجموعات.
// priceItems يُسعّر الأصنافَ — **ولا يُقيّدها بمتجرٍ واحد.**
//
// كان يشترط `merchant_id = $2` **لأن الطلبَ كان من مصدرٍ واحد**. وبعد أن صار
// من مصدرين **صار الشرطُ يُسقط نصفَ السلّة صامتاً**: يُقرأ الصنفُ فلا يوجد،
// فيُردّ `ErrBadItems` — **ورسالةٌ تقول «صنفٌ غير صالح» عن صنفٍ صالحٍ تماماً.**
//
// **والحارسُ لم يسقط بل انتقل**: `SourcesOf` تفحص السقفَ قبل أن يُسعَّر شيء.
func (s *Service) priceItems(ctx context.Context, q dbtx.Querier, inputs []ItemInput) ([]OrderItem, int64, error) {
	items := make([]OrderItem, 0, len(inputs))
	var subtotal int64
	rule := pricing.RuleFrom(ctx, s.settings.On(q))

	for _, in := range inputs {
		if in.Qty < 1 || in.Qty > 50 {
			return nil, 0, ErrBadQty
		}
		// **سعرُ البيع يُحسب هنا لا يُقرأ.**
		//
		// `menu_items.price` قد يكون قديماً: **الهامشُ إعدادٌ يملك المالكُ
		// تغييرَه في أيّ لحظة**، ولو قُرئ العمودُ المخزَّن لَبِيع بسعر الأمس
		// حتى يُعاد حسابُ ألف صنف. **وحسبةٌ عند الطلب لا تتخلّف أبداً.**
		//
		// والتجاوزان يُقرآن مع الصنف في استعلامٍ واحد: **الصنفُ يرث تصنيفَه،
		// والتصنيفُ يرث العام.**
		var it OrderItem
		var available bool
		// **والطبقةُ الوسطى قسمُ المنصة لا تصنيفُ المتجر.**
		//
		// الشاورما تُسعَّر كشاورما **سواءٌ جاءت من مطعمٍ أو مشاوٍ أو
		// كافتيريا**. وتصنيفُ المتجر يصف بائعَه لا سلعتَه، **وهامشٌ يتبع
		// البائعَ يجعل الصنفَ الواحد بسعرين.**
		var itemMargin, sectionMargin *int64
		err := q.QueryRow(ctx, `
			SELECT mi.id, mi.name, mi.merchant_price, mi.available AND mi.approved,
			       mi.margin_override, ps.margin_override, mi.merchant_id::text,
			       mi.image_media_id::text
			FROM menu_items mi
			LEFT JOIN platform_sections ps ON ps.id = mi.platform_section_id
			WHERE mi.id = $1`, in.MenuItemID).
			Scan(&it.MenuItemID, &it.Name, &it.MerchantPrice, &available,
				&itemMargin, &sectionMargin, &it.MerchantID, &it.ImageMediaID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, ErrItemGone
		}
		if err != nil {
			return nil, 0, err
		}
		// **والحجبُ في مسار الطلب لا في العرض وحدَه.**
		//
		// إخفاءُ صنفٍ من التصفّح لا يمنع طلبَه: **سلّةٌ فُتحت قبل التعليق
		// ما زالت تحمل معرّفَه**، ورابطٌ محفوظٌ يُفتح، **ونداءُ الطلب لا يمرّ
		// على شاشة.** فالحارسُ حيث يُقرّر لا حيث يُعرض — **وهي عائلةُ «قاعدةٌ
		// تُطبَّق في الشاشة ولا يفرضها المحرّك» التي تكرّرت.**
		//
		// **ورسالةٌ واحدةٌ للحالين**: «هذا الصنف غير متاح الآن» — والزبونُ لا
		// شأنَ له بأنّ سببَه نفادٌ أو مراجعةٌ عندنا.
		if !available {
			return nil, 0, ErrItemUnavailable
		}
		it.UnitPrice = rule.SalePrice(it.MerchantPrice, itemMargin, sectionMargin)

		// **والخصمُ يمرّ في اللقطة لا في الشاشة وحدَها.**
		//
		// **سعرٌ مشطوبٌ في العرض ثمنُه صفرٌ في الدفتر خدعة.** واللقطةُ هي ما
		// تقرؤه التسويةُ كلُّها، **فيقع الخصمُ فيها مرّةً ولا يُحسب ثانيةً.**
		//
		//	تتحمّله المنصة  ←  سعرُ البيع ينزل وسعرُ الشراء كما هو
		//	                   **فالهامشُ يضيق** — والمتجرُ يقبض كاملاً
		//	يتحمّله المتجر  ←  ينزلان معاً بالمقدار نفسِه
		//	                   **فالهامشُ كما هو** — والمتجرُ يقبض أقلّ
		//
		// **ولا يُقرأ من ذاكرةٍ محمّلة**: عرضٌ يُنزَل وطلبٌ يُبنى في اللحظة
		// نفسِها، **والذاكرةُ تُعطي سعراً انتهى.**
		// **والخصمُ نسبةً أو مبلغاً ثابتاً** (قرارُ المالك ٢٠٢٦-٠٩-٣٠) —
		// **ويُقرأ بـ`LiveCut` لا بـ`LiveDiscount`**: الثانيةُ تردّ النسبةَ
		// وحدَها، **فعرضٌ بمبلغٍ ثابتٍ كان يمرّ عليها بصفرٍ فلا يُخصَم في
		// الطلب** — **ويرى الزبونُ سعراً مخفوضاً في الشاشة ويُحاسَب
		// كاملاً.** وهو أسوأُ عطبٍ يمكن أن تُحدثه هذه الميزة.
		if s.offers != nil && it.MenuItemID != nil {
			pctP, amtP, by := s.offers.LiveCut(ctx, q, *it.MenuItemID)
			if offers.Cut(it.UnitPrice, pctP, amtP) > 0 {
				before := it.UnitPrice
				it.UnitPrice = offers.AfterCut(before, pctP, amtP)
				// **والخصمُ يُكتب في البند** — فتُقرأ كلفتُه على المنصّة أو
				// على المتجر بلا إعادة حساب (قرارُ المالك ٢٠٢٦-١٠-٠٤).
				it.OfferCut = before - it.UnitPrice
				it.OfferBorneBy = by
				if by == offers.ByMerchant {
					// **وينزل سعرُ الشراء بالمقدار نفسِه لا بالنسبة نفسِها**:
					// النسبةُ على سعرِ بيعٍ أكبرَ تُنتج خصماً أكبر، **فيتحمّل
					// المتجرُ أكثرَ ممّا وُعد به الزبون.**
					cut := before - it.UnitPrice
					if cut > it.MerchantPrice {
						cut = it.MerchantPrice
					}
					it.MerchantPrice -= cut
				}
			}
		}
		it.Qty = in.Qty
		it.Note = in.Note
		it.Options = []OptionSnapshot{}

		// الخيارات: يجب أن تتبع مجموعات هذا الصنف وتحترم أدنى/أقصى اختيار
		type groupRule struct{ min, max, chosen int }
		rules := map[string]*groupRule{}
		gRows, err := q.Query(ctx,
			`SELECT id, min_select, max_select FROM modifier_groups WHERE item_id = $1`, in.MenuItemID)
		if err != nil {
			return nil, 0, err
		}
		for gRows.Next() {
			var id string
			var mn, mx int
			if err := gRows.Scan(&id, &mn, &mx); err != nil {
				gRows.Close()
				return nil, 0, err
			}
			rules[id] = &groupRule{min: mn, max: mx}
		}
		gRows.Close()

		// **المشروبُ بعدده** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — انظر `ItemInput.OptionQty`.
		// **والحقلُ الغائبُ هو العميلُ القديم**: السلوكُ القديمُ كما هو.
		perDrink := in.OptionQty != nil
		optIDs := in.OptionIDs
		if perDrink {
			// **والمشروبُ يُعرف من مفتاحه** — يُضاف ما ليس في `option_ids`، بترتيبٍ
			// ثابتٍ (فسطران متطابقان يُدمجان).
			listed := map[string]bool{}
			for _, id := range in.OptionIDs {
				listed[id] = true
			}
			extra := make([]string, 0, len(in.OptionQty))
			for id, n := range in.OptionQty {
				if n < 0 || n > maxDrinkQty {
					return nil, 0, ErrBadQty
				}
				if !listed[id] {
					extra = append(extra, id)
				}
			}
			sort.Strings(extra)
			optIDs = append(append([]string{}, in.OptionIDs...), extra...)
		}

		for _, optID := range optIDs {
			var groupID, groupName, optName string
			var delta int64
			var optAvailable, isDrink bool
			err := q.QueryRow(ctx, `
				SELECT g.id, g.name, o.name, o.price_delta, o.available,
				       -- **والمشروبُ بعلَمه أو باسمه** (بلاغُ المالك ٢٠٢٦-١٠-٣١) — التطبيقُ
				       -- والموقعُ يعرفانه بالاسم «مشروبات»، فمجموعةٌ صنعها المتجرُ بيده
				       -- بهذا الاسم كانت تُرسَل بأعدادها فيُردّ الطلبُ كلُّه «تحقّق من البيانات».
				       (g.store_drinks OR btrim(g.name) = $3)
				FROM modifier_options o
				JOIN modifier_groups g ON g.id = o.group_id
				WHERE o.id = $1 AND g.item_id = $2`, optID, in.MenuItemID, drinksGroupName).
				Scan(&groupID, &groupName, &optName, &delta, &optAvailable, &isDrink)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, 0, ErrBadItems
			}
			if err != nil {
				return nil, 0, err
			}
			dQty, hasQty := in.OptionQty[optID]
			if perDrink && hasQty && !isDrink {
				// **والعددُ للمشروب وحدَه** — خيارٌ آخرُ يتبع عددَ الصنف دائماً.
				return nil, 0, ErrBadItems
			}
			if perDrink && isDrink && dQty == 0 {
				// **صفرٌ أو غيابٌ = لم يُختر.**
				continue
			}
			if !optAvailable {
				// **والخيارُ يُسمّى** (تدقيقُ ٢٠٢٦-١٠-٢٨) — كان يُقال «الصنفُ نفد»
				// والصنفُ قائمٌ وخيارٌ واحدٌ منه نفد. **والرمزُ نفسُه للعملاء القدامى.**
				return nil, 0, &OptionUnavailableError{Option: optName}
			}
			rules[groupID].chosen++
			if perDrink && isDrink {
				// **بندٌ مستقلٌّ بعدده** — سعرُ البيع وسعرُ الشراء فرقُ الخيار نفسُه
				// كما كان يُضاف إليهما، **فلا هامشَ عليه ولا خصمَ عرضٍ**؛ والمتجرُ
				// يقبض ثمنَ ما صنعه بالضبط.
				oid := optID
				it.drinks = append(it.drinks, OrderItem{
					Name: optName, UnitPrice: delta, MerchantPrice: delta,
					MerchantID: it.MerchantID, Qty: dQty, Options: []OptionSnapshot{},
					DrinkOptionID: &oid,
				})
				continue
			}
			// **الفارقُ يُضاف إلى السعرين معاً.**
			//
			// «جبنة إضافية +٢٠٠٠» ثمنٌ يقبضه المتجرُ كما يقبض أصلَ الصنف،
			// **فإضافتُه إلى سعر البيع وحدَه تجعله هامشاً لنا** — ونربح على
			// ما لم نضف إليه شيئاً، **ويُحرم المتجرُ ثمنَ ما صنعه.**
			it.MerchantPrice += delta
			it.UnitPrice += delta
			it.Options = append(it.Options, OptionSnapshot{ID: optID, Group: groupName, Name: optName, PriceDelta: delta})
		}
		for _, r := range rules {
			if r.chosen < r.min || r.chosen > r.max {
				return nil, 0, ErrBadItems
			}
		}

		subtotal += it.UnitPrice * int64(it.Qty)
		for _, d := range it.drinks {
			subtotal += d.UnitPrice * int64(d.Qty)
		}
		items = append(items, it)
	}
	return mergeSame(items), subtotal, nil
}

// ══════════════════════════════════════════════════════════════════════
// **وسطران لصنفٍ واحدٍ يُدمجان**
// ══════════════════════════════════════════════════════════════════════
//
// (قرارُ المالك ٢٠٢٦-٠٨-١٢: «مكتوب برغر برغر، وهي لازم برغر ×٢ — نفس
//
//	النوع ما في داعي نكتبها بهيك طريقة».)
//
// **والسلّةُ ترسل سطرين حين يُضاف الصنفُ مرّتين** — فتُقرأ في أربع
// شاشات: بطاقةُ الزبون، وورقةُ المتجر، والفاتورة، ولوحةُ الإدارة.
//
// **وورقةُ المطبخ أخطرُها**: «برغر» ثمّ «برغر» تُقرأ سطرين متشابهين
// فيُظنّ أحدُهما مكرّراً بالخطأ، **فيُصنع واحدٌ ويُشكى نقصٌ.** و«برغر
// ×٢» لا تُقرأ إلّا وجهاً واحدا.
//
// **والدمجُ هنا لا في العرض**: أربعُ شاشاتٍ تدمج كلٌّ بطريقتها **تفترق
// يوما**، والقاعدةُ تبقى فيها سطران — **فيُحسب الصنفُ مرّتين في تقرير
// «أكثرُ ما يُطلب».**
//
// # وما يُعدّ «نفسَه»
//
// **الصنفُ والإضافاتُ والملاحظة**: «برغر بلا بصل» غيرُ «برغر» — **ومن
// دمجهما أسقط طلبَ صاحبه.** والسعرُ يتبع الإضافات، فلا يُقارَن وحدَه.
func mergeSame(items []OrderItem) []OrderItem {
	out := make([]OrderItem, 0, len(items))
	for _, it := range items {
		merged := false
		for i := range out {
			if sameLine(&out[i], &it) {
				out[i].Qty += it.Qty
				out[i].drinks = append(out[i].drinks, it.drinks...)
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, it)
		}
	}
	// **ومشروباتُ الصنف الواحد تُدمج بخيارها** — «عيران ×٢» لا «عيران» مرّتين.
	for i := range out {
		out[i].drinks = mergeDrinks(out[i].drinks)
	}
	return out
}

// mergeDrinks يجمع مشروباً تكرّر تحت صنفٍ واحد — **ما لم يتجاوز سقفَ البند (٥٠).**
func mergeDrinks(ds []OrderItem) []OrderItem {
	if len(ds) < 2 {
		return ds
	}
	out := make([]OrderItem, 0, len(ds))
	for _, d := range ds {
		merged := false
		for i := range out {
			if *out[i].DrinkOptionID == *d.DrinkOptionID && out[i].UnitPrice == d.UnitPrice &&
				out[i].Qty+d.Qty <= 50 {
				out[i].Qty += d.Qty
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, d)
		}
	}
	return out
}

// sameLine **أهما سطرٌ واحدٌ كُتب مرّتين؟**
func sameLine(a, b *OrderItem) bool {
	if a.MenuItemID == nil || b.MenuItemID == nil {
		// **وصنفٌ بلا معرّفٍ لا يُدمج** — لا يُعرف أهو هو.
		return false
	}
	if *a.MenuItemID != *b.MenuItemID || a.Note != b.Note ||
		a.UnitPrice != b.UnitPrice || len(a.Options) != len(b.Options) {
		return false
	}
	// **والإضافاتُ تُقارَن بترتيبها** — هي كما أرسلتها السلّة، وسطرٌ
	// أُضيف مرّتين من الشاشة نفسِها يحمل ترتيبَها نفسَه.
	for i := range a.Options {
		if a.Options[i].ID != b.Options[i].ID {
			return false
		}
	}
	return true
}

// validatePromo يتحقق من كل قواعد الكود ويعيد الخصم (وقد يصفّر رسم التوصيل).
func (s *Service) validatePromo(ctx context.Context, q wallet.Querier, code, customerID string, subtotal int64, deliveryFee *int64) (*string, int64, error) {
	var id, kind string
	var value, minOrder int64
	var firstOnly, oncePerUser, active bool
	var maxUses *int
	var usedCount int
	var expiresAt *time.Time
	var maxDiscount *int64
	var approvalState, boundUser string
	// **و`FOR UPDATE` هي القفل**: من وصل ثانياً ينتظر أن تُودَع الأولى، **ثمّ
	// يقرأ عدّاداً محدَّثاً وقيداً مكتوباً** — فيُردّ كما يجب.
	err := q.QueryRow(ctx, `
		SELECT id, kind, value, min_order, first_order_only, once_per_user,
		       max_uses, used_count, expires_at, active, max_discount, approval_state,
		       COALESCE(bound_user_id::text, '')
		FROM promo_codes WHERE code = $1 FOR UPDATE`, code).
		Scan(&id, &kind, &value, &minOrder, &firstOnly, &oncePerUser,
			&maxUses, &usedCount, &expiresAt, &active, &maxDiscount, &approvalState, &boundUser)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, ErrInvalidPromo
	}
	if err != nil {
		return nil, 0, err
	}

	// **ولكلّ سببٍ رمزُه** (قرارُ المالك ٢٠٢٦-١٠-١٥) — بترتيب ما يُصلحه الزبون: ما
	// لا يُصلَح أوّلاً (غائبٌ · انتهى · خلص)، ثمّ الحدُّ الأدنى ومعه رقمُه.
	switch {
	case !active, approvalState != "ok":
		return nil, 0, ErrInvalidPromo
	// **وكودٌ مربوطٌ بحسابٍ لا يستعمله غيرُه** (قرارُ المالك ٢٠٢٦-١١-٠٦) — مكافأةُ البلاغ.
	case boundUser != "" && boundUser != customerID:
		return nil, 0, ErrPromoNotYours
	case expiresAt != nil && time.Now().After(*expiresAt):
		return nil, 0, ErrPromoExpired
	case maxUses != nil && usedCount >= *maxUses:
		return nil, 0, ErrPromoExhausted
	case subtotal < minOrder:
		e := *ErrPromoMinOrder
		e.Details = map[string]any{"min_order": minOrder}
		return nil, 0, &e
	}

	// ══════════════════════════════════════════════════════════════
	// **«مرّةً لكلّ مستخدم» و«أوّلُ طلب» بالرقم لا بالحساب**
	// ══════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣ — كهديّة التسجيل والدعوة.) **من حذف
	// حسابَه وعاد بالرقم نفسِه لا يأخذ الكودَ مرّةً ثانية**: الاستعمالُ يحمل
	// بصمةَ الرقم (`phone_hash_of`)، **والحذفُ يحجز بصمةَ من له طلبات**
	// (`promo_first_order` في `phone_claims`).
	if oncePerUser {
		var used bool
		if err := q.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM promo_redemptions
			              WHERE promo_id = $1
			                AND (user_id = $2::uuid
			                     OR (phone_hash IS NOT NULL
			                         AND phone_hash = phone_hash_of($2::uuid))))`,
			id, customerID).Scan(&used); err != nil {
			return nil, 0, err
		}
		if used {
			return nil, 0, ErrPromoUsed
		}
	}
	if firstOnly {
		var hasOrders bool
		if err := q.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM orders WHERE customer_id = $1::uuid
				AND status NOT IN ('cancelled','rejected','failed'))
			    OR EXISTS(SELECT 1 FROM phone_claims
			              WHERE kind = 'promo_first_order'
			                AND phone_hash = phone_hash_of($1::uuid))`,
			customerID).Scan(&hasOrders); err != nil {
			return nil, 0, err
		}
		if hasOrders {
			return nil, 0, ErrPromoFirstOrder
		}
	}

	return &id, promoCut(kind, value, maxDiscount, subtotal, deliveryFee), nil
}

// promoCut **أثرُ كودٍ صالحٍ على بضاعةٍ بعينها** — خصمُه، وقد يصفّر رسمَ التوصيل.
//
// **ومعادلةٌ واحدةٌ لبابين**: إنشاءُ الطلب (`validatePromo`) وإعادةُ حسابه حين
// يُحذف صنفٌ غيرُ متوفّر (`item_unavailable.go`). **وخصمٌ يُحسب في موضعين يفترق.**
func promoCut(kind string, value int64, maxDiscount *int64, subtotal int64, deliveryFee *int64) int64 {
	var discount int64
	switch kind {
	case "percent":
		discount = subtotal * value / 100
		// **وسقفٌ بالليرة لكود النسبة** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٢).
		if maxDiscount != nil && discount > *maxDiscount {
			discount = *maxDiscount
		}
	case "fixed":
		discount = value
	case "free_delivery":
		*deliveryFee = 0
	}
	// ══════════════════════════════════════════════════════════════
	// **والخصمُ لا يتجاوز سعرَ البضاعة — أيّاً كان الكود**
	// ══════════════════════════════════════════════════════════════
	//
	// كودٌ بنسبة ١٥٠ كان يخصم ١٥٠٠٠ من بضاعةٍ بـ١٠٠٠٠ **فيأكل التوصيلَ
	// ويصير المجموعُ صفراً** — **وينكسر فحصُ الدفتر** (المجموع = البضاعة +
	// التوصيل − الخصم). **والحارسُ هنا لا في الشاشة وحدَها.**
	discount = min64(discount, subtotal)
	if discount < 0 {
		discount = 0
	}
	return discount
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// PromoPreview أثرُ الكود قبل الطلب — **ليُرى قبل أن يُضغط الزرّ.**
type PromoPreview struct {
	Valid       bool  `json:"valid"`
	Discount    int64 `json:"discount"`
	DeliveryFee int64 `json:"delivery_fee"`
	// Reason **رمزُ الرفض** — هو نفسُه الذي يردّه إنشاءُ الطلب (قرارُ المالك ٢٠٢٦-١٠-١٥)،
	// و`MinOrder` الحدُّ الأدنى مع `promo_min_order`.
	Reason   string `json:"reason,omitempty"`
	MinOrder int64  `json:"min_order,omitempty"`
	// Kind **نوعُ الكود** و DeliveryWaived **ما أُعفي منه من التوصيل** — فكودُ التوصيل
	// المجانيّ يُقال «توصيل مجاني» لا «خصم ٠».
	Kind           string `json:"kind,omitempty"`
	DeliveryWaived int64  `json:"delivery_waived"`

	// Changes **أتبدّل الخصمُ عمّا رآه؟** (`PR`، ٢٠٢٦-٠٩-١٥)
	//
	// **ووعدٌ بخصمٍ سقط أسوأُ من لا خصم** — **ومن قرأ مجموعاً ثمّ
	// دُفع غيرُه ظنّ أنّه خُدع.**
	//
	// **والمقارنةُ هنا لا في التسعيرة** — **فالتسعيرةُ عامّةٌ بلا
	// صاحب**، **وقواعدُ الكود فيها «مرّةً لكلّ مستخدم» و«لأوّل
	// طلب»**: **ومعاينةٌ بلا صاحبٍ تَعِد بما لا يقع.**
	Changes []Change `json:"changes,omitempty"`
}

// PreviewPromo يقول ما يفعله الكودُ بلا أن يفعله.
//
// # ما كان
//
// (كشفه فحصٌ يدويٌّ ٢٠٢٦-٠٨-٠٨.) السلّةُ تحمل حقلَ كودٍ **وترسله مع الطلب
// فقط**. فيكتب الزبونُ كودَه فلا يتحرّك رقمٌ ولا تظهر كلمة — **لا خصمٌ ولا
// «هذا الكود لا يصلح»** — حتّى يضغط «تأكيد الطلب» ويرى النتيجةَ بعد فوات
// اللحظة التي كان يملك فيها أن يبدّل.
//
// **ومن كتب كوداً منتهياً ظنّ أنّه نال خصماً** حتّى تصله الفاتورة.
//
// # ولماذا تُنادي `validatePromo` لا تعيد كتابتها
//
// القواعدُ سبعٌ: فعّالٌ · لم ينتهِ · لم يبلغ سقفَه · الحدُّ الأدنى · مرّةً
// لكلّ مستخدم · لأوّل طلبٍ فقط · ونوعُ الخصم. **وقاعدةٌ مكتوبةٌ في موضعين
// تفترق** — فتَعِد الشاشةُ بخصمٍ يرفضه الخادمُ عند الطلب، **وهو أسوأُ من
// ألّا تَعِد بشيء.**
//
// **والمعاينةُ تجري في معاملةٍ تُلغى**: `validatePromo` تقفل الصفَّ
// بـ`FOR UPDATE` لأنّها تُستعمل عند الطلب، **والإلغاءُ يحرّره فوراً** ولا
// يترك أثراً — لا عدّادَ يزيد ولا قيدَ يُكتب.
func (s *Service) PreviewPromo(ctx context.Context, code, customerID string, subtotal, deliveryFee int64) (PromoPreview, error) {
	out := PromoPreview{DeliveryFee: deliveryFee}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return out, err
	}
	// **ولا `Commit` أبداً** — المعاينةُ تقرأ ولا تكتب.
	defer func() { _ = tx.Rollback(ctx) }()

	fee := deliveryFee
	_, discount, err := s.validatePromo(ctx, tx, code, customerID, subtotal, &fee)
	if err != nil {
		// **غيرُ صالحٍ ليس خطأً** — جوابٌ يُعرض، **وبرمز سببه** كما يردّه الطلب.
		if code, details, ok := PromoRejection(err); ok {
			out.Reason = code
			if v, ok := details["min_order"].(int64); ok {
				out.MinOrder = v
			}
			return out, nil
		}
		return out, err
	}
	out.Valid = true
	out.Discount = discount
	out.DeliveryFee = fee
	out.DeliveryWaived = deliveryFee - fee
	_ = tx.QueryRow(ctx, `SELECT kind FROM promo_codes WHERE code = $1`, code).Scan(&out.Kind)
	return out, nil
}

// promoRejections **رموزُ رفض الكود** — للمعاينة ولمن يقرأ خطأَ الطلب.
var promoRejections = map[string]bool{
	ErrInvalidPromo.Code: true, ErrPromoMinOrder.Code: true, ErrPromoUsed.Code: true,
	ErrPromoFirstOrder.Code: true, ErrPromoExhausted.Code: true, ErrPromoExpired.Code: true,
	ErrPromoNotYours.Code: true,
}

// PromoRejection **أهذا رفضٌ للكود؟** — رمزُه وتفاصيلُه.
func PromoRejection(err error) (string, map[string]any, bool) {
	var e *httpx.AppError
	if errors.As(err, &e) && promoRejections[e.Code] {
		return e.Code, e.Details, true
	}
	return "", nil, false
}

// sourceOf مصدرُ الأصناف — **ويلزم أن يكون واحداً.**
//
// # لماذا واحدٌ اليوم
//
// الطلبُ متعدّدُ المصادر قرارٌ مُتَّفقٌ عليه (سقفُ اثنين وشرطُ قرب)، **لكنّه
// يغيّر التوصيلَ والتسوية معاً**: مسارُ سائقٍ إلى بابين، ورسمٌ إضافيّ،
// ومستحقّان لمتجرين. **وفتحُه قبل أن يُبنى ذلك كلُّه يُنتج طلباتٍ لا يعرف
// المحرّكُ كيف يسوّيها.**
//
// **فيُردّ صراحةً لا يُقبل صامتاً**: من طلب من مصدرين يُقال له، **ولا يُترك
// طلبٌ نصفُه في مطبخٍ ونصفُه في آخر بلا من يجمعهما.**
func (s *Service) sourceOf(ctx context.Context, items []ItemInput) (string, error) {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.MenuItemID)
	}
	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT merchant_id::text FROM menu_items WHERE id = ANY($1::uuid[])`, ids)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	found := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", err
		}
		found = append(found, id)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		// **صنفٌ لا وجودَ له** — والخطأُ يُقال باسمه لا بـ«لا مصدر».
		return "", ErrBadItems
	}
	return "", ErrMultiSource
}

// publishWalletsOf يُبلّغ كلَّ من تحرّكت محفظتُه في هذا الطلب.
//
// # المسألة
//
// تسويةُ الطلب تقيّد في محافظَ عدّة: المتجرُ عند الاستلام، والسائقُ والمندوبُ
// والخزينةُ عند التسليم، والزبونُ عند الاسترجاع. **ولم تكن تبثّ لأحدٍ منهم.**
//
// فيسلّم السائقُ ويُقيَّد له أجرُه **وشارةُ محفظته في الشريط لا تتحرّك** —
// يُحدّث الصفحةَ بيده أو يظنّ أنّه لم يُقيَّد له شيء. **ورقمٌ لا يتحرّك حين
// يتحرّك المالُ يجعل صاحبَه يشكّ في الشاشة كلِّها.**
//
// **وقد عولج مرّةً في التعويض** (٢٠٢٦-٠٨-٠٣) **بمعالِجٍ واحدٍ لا في المصدر**
// — فعاد من بابٍ آخر.
//
// # ولماذا يُقرأ من الدفتر لا يُعدّ باليد
//
// **الدفترُ يقول من قُيّد له فعلاً**، والعدُّ باليد يقول من ظننّا أنّنا
// قيّدنا له. **ومسارٌ يُضاف غداً يُقيّد لطرفٍ خامسٍ ولا يُضاف إلى القائمة**
// — فيبقى صاحبُه بلا خبرٍ ولا يظهر ذلك في أيّ خطأ.
//
// **ويُنادى بعد الإيداع لا داخلَه**: القيدُ في معاملةٍ لم تُودَع بعدُ **يجعل
// الشاشةَ تقرأ رصيداً لم يُكتب** فتُظهر القديمَ وتظنّ أنّها تحدّثت.
func (s *Service) publishWalletsOf(ctx context.Context, orderID string) {
	rows, err := s.db.Query(ctx,
		`SELECT DISTINCT user_id::text FROM wallet_transactions WHERE ref = $1`, orderID)
	if err != nil {
		s.logger.Error("تعذّر بثُّ تحديث المحافظ", "order", orderID, "error", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return
		}
		// **وموضوعُ `user:` يشترك فيه كلُّ مستخدمٍ مهما كان دورُه** — فهو
		// البابُ الذي لا يبقى أحدٌ خارجَه.
		s.pub.Publish("user:"+id, map[string]any{"type": "wallet"})
	}
}

// checkOpenLimit **سقفُ الطلبات المفتوحة للزبون — قاعدةٌ واحدةٌ لنوعَي الطلب.**
//
// **كانت مكتوبةً داخلَ `Create`**، فلمّا جاء الطلبُ الخاصّ كان أمامي أن أنسخها
// — **ونسختان تفترقان**: يُرفع السقفُ للعاديّ ويبقى الخاصُّ على القديم، **أو
// يصير الخاصُّ باباً يلتفّ به على السقف** فيفتح ما شاء.
//
// **ولا تُطبَّق على من يطلب بالنيابة** — المكتبُ يفتح طلبات الهاتف لزبائنَ شتّى،
// **وسقفُ زبونٍ لا يُقاس بحسابِ من كتبه.** (والمنادي هو من يقرّر ذلك.)
func (s *Service) checkOpenLimit(ctx context.Context, q dbtx.Querier, customerID string) error {
	cap := s.settingInt(ctx, "orders.max_open_per_customer")
	if cap <= 0 {
		return nil
	}
	var open int64
	if err := q.QueryRow(ctx, `
		SELECT count(*) FROM orders
		WHERE customer_id = $1 AND closed_at IS NULL`, customerID).Scan(&open); err != nil {
		return err
	}
	if open >= cap {
		return ErrTooManyOpen
	}
	return nil
}

// checkCODLimit **سقفُ النقد غيرِ المسدَّدِ بذمّة الزبون — للطلب العاديّ والخاصّ معاً.**
//
// # ولماذا مجموعٌ لا طلبٌ واحد
//
// **سقفٌ على الطلب الواحد وحدَه يُلتفّ عليه بالتفريق**: شراءٌ كبيرٌ يُقسَّم
// طلباتٍ صغيرةً نقديّةً فيمرّ كلُّها. **فالحدُّ على المجموع**: ما بذمّته من
// نقدٍ مفتوحٍ (`incoming` مستثنًى منه إن كان طلباً قائماً يُؤكَّد) **زائدَ**
// نقدِ هذا الطلب.
//
// # وقيمةُ النقد تختلف بنوع الطلب
//
// **العاديُّ يحمل نقدَه في `cash_due`، والخاصُّ في `total`** (نقدُ الخاصّ
// لا يُكتب في `cash_due` بل يبقى صفراً) — **فالمجموعُ يفرّق بينهما بـ`kind`.**
// والمحفظيُّ كلُّه نقدُه صفرٌ فلا يدخل أصلاً — **والمقسومُ يدخل بنقده** (`cash_due`).
//
// # وعلى المفتوح لا على ما مضى
//
// **`closed_at IS NULL`** — القاعدةُ نفسُها التي يقيس بها `checkOpenLimit`:
// المُسلَّمُ (قُبض نقدُه) والمُلغى والمرفوضُ والفاشلُ كلُّها أُغلقت فخرجت،
// **فيتّسع للزبون بقدر ما يُغلق.**
//
// **والقفلُ على الزبون معقودٌ قبل النداء** (`customer-admit:`) — فطلبان
// متزامنان لا يقرآن السقفَ نفسَه فيمرّان معاً (`COD-07`). والصفرُ يُطفئ
// الحارسَ. **ويُقرأ الإعدادُ بمنفّذ المعاملة** (`s` وحدةٌ مربوطةٌ بها) —
// فلا وصلةَ ثانيةٌ تُطلَب والأولى بيده (`XG-46`).
func (s *Service) checkCODLimit(ctx context.Context, q dbtx.Querier, customerID, excludeOrderID string, incoming int64) error {
	if incoming <= 0 {
		return nil
	}
	limit := s.settingInt(ctx, "customers.cod_limit")
	if limit <= 0 {
		return nil
	}
	// **الطلبُ القائمُ الذي يُؤكَّد يُستثنى من المجموع** — وإلّا حُسب مرّتين:
	// مرّةً في `current` ومرّةً في `incoming`. **والعاديُّ لم يُدرَج بعد فلا
	// شيءَ يُستثنى** — يُمرَّر معرّفٌ صفريٌّ لا يطابق أيَّ طلبٍ حقيقيّ.
	exclude := excludeOrderID
	if exclude == "" {
		exclude = "00000000-0000-0000-0000-000000000000"
	}
	// **وثمنُ مشترياتٍ بالدولار نقدٌ بذمّته بمعادله** (قرارُ المالك ٢٠٢٦-١١-٠٩) — أيّاً كانت طريقةُ
	// دفع الأجرة: المحفظةُ ليرةٌ وحدَها، فالدولارُ يُدفع نقداً للسائق.
	var current int64
	if err := q.QueryRow(ctx, `
		SELECT COALESCE(SUM(CASE WHEN kind = 'custom' AND payment_method = 'cash'
		                         THEN total ELSE cash_due END + goods_usd_syp), 0)
		FROM orders
		WHERE customer_id = $1::uuid
		  -- **والنقدُ بذمّته من cash_due لا من الطريقة** (قرارُ المالك ٢٠٢٦-١١-٠٩): «التوصيل
		  -- من المحفظة والباقي كاش» طريقتُه wallet ونقدُه ثمنُ البضاعة. **والدولارُ بمعادله.**
		  AND (payment_method = 'cash' OR cash_due > 0 OR goods_usd_syp > 0)
		  AND closed_at IS NULL
		  AND id <> $2::uuid`,
		customerID, exclude).Scan(&current); err != nil {
		return err
	}
	if current+incoming > limit {
		return ErrCODLimitExceeded
	}
	return nil
}
