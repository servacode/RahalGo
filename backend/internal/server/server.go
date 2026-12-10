// Package server يبني موجّه HTTP وطبقة الوسطاء.
// البنية الطبقية الملزمة: handlers → services → repositories (GROUND-RULES §3).
package server

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/servacode/rahalgo/backend/internal/auth"
	"github.com/servacode/rahalgo/backend/internal/authz"
	"github.com/servacode/rahalgo/backend/internal/campaigns"
	"github.com/servacode/rahalgo/backend/internal/cartreminder"
	"github.com/servacode/rahalgo/backend/internal/cashbox"
	"github.com/servacode/rahalgo/backend/internal/catalog"
	"github.com/servacode/rahalgo/backend/internal/comms"
	"github.com/servacode/rahalgo/backend/internal/config"
	"github.com/servacode/rahalgo/backend/internal/geo"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/incentives"
	"github.com/servacode/rahalgo/backend/internal/media"
	"github.com/servacode/rahalgo/backend/internal/mediascan"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/offers"
	"github.com/servacode/rahalgo/backend/internal/opsmap"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/platform"
	"github.com/servacode/rahalgo/backend/internal/prizes"
	"github.com/servacode/rahalgo/backend/internal/push"
	"github.com/servacode/rahalgo/backend/internal/realtime"
	"github.com/servacode/rahalgo/backend/internal/referrals"
	"github.com/servacode/rahalgo/backend/internal/roadmatch"
	"github.com/servacode/rahalgo/backend/internal/routing"
	"github.com/servacode/rahalgo/backend/internal/settings"
	"github.com/servacode/rahalgo/backend/internal/shamcash"
	"github.com/servacode/rahalgo/backend/internal/support"
	"github.com/servacode/rahalgo/backend/internal/textguard"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

type Server struct {
	// stepUpOff **لا تأكيدَ بالكلمة على الأفعال الحسّاسة** — قرارُ المالك
	// ٢٠٢٦-١٠-٢٢. يضبطه المحرّكُ عند الإقلاع (`DisableStepUp`)، والاختباراتُ
	// تبقيه قائماً لتحرس الباب إن أُعيد.
	stepUpOff bool
	cfg       *config.Config
	logger    *slog.Logger
	pg        *pgxpool.Pool
	rdb       *redis.Client
	tokens    *auth.TokenIssuer
	identity  *identity.Service
	catalog   *catalog.Service
	settings  *settings.Store
	// platform **دوامُ المنصّة وإيقافُها المؤقّت** — `PH`.
	platform *platform.Service
	// comms **حديثُ الطلب** — قناةٌ واحدةٌ لطرفيه بلا رقمٍ بينهما.
	comms   *comms.Service
	wallet  *wallet.Service
	orders  *orders.Service
	cashbox *cashbox.Service
	support *support.Service
	// textguard **حارسُ النصوص** — كلُّ ما يكتبه إنسانٌ يمرّ به (`text_limits.go`).
	// **و`nil` صالح** — يعمل بالقائمة المدمجة.
	textguard    *textguard.Guard
	incentives   *incentives.Service
	offers       *offers.Service
	campaigns    *campaigns.Service
	referrals    *referrals.Service
	prizes       *prizes.Service
	cartReminder *cartreminder.Service
	media        *media.Service
	hub          *realtime.Hub
	geo          *geo.Service
	// odoPrune **محوُ صور العدّاد مرّةً بالساعة** (`driver_odometer.go`).
	odoPrune odoPruneGate
	// route **محرّكُ المسارات** — وفارغٌ يعني الخطَّ المستقيم.
	// route **محرّكُ المسارات بعقده لا بصنفه** — المرحلة ٨أ.
	//
	// **والخادمُ لا يعرف أيَّ محرّكٍ يردّ** — يعرف أنّه يردّ
	// `Route` و`RouteSet`. **ولا يعلم به الجوّالُ أصلاً** (البند ٢).
	route routing.Backend
	// routeEngine **اسمُ المحرّك المختار** (`osrm`/`valhalla`) — للسجلّ
	// ولمفتاح المخبأ وحدَهما (٢٠٢٦-١٠-٠٢).
	routeEngine string
	// osrm **عقدُ OSRM ومطابقتُه** — الارتباطُ ميزةُ OSRM وحدَه، فيبقى
	// عليه وإن رسم Valhalla المسار. وبلا `OSRM_URL` يُعطَّل بهدوء.
	osrm   routing.Correlator
	notify *notifications.Service
	push   *push.Service
	// locWatch **من انقطع موقعُه وهو في الدوام** — driver_location_watch.go.
	locWatch  locWatch
	otpStatus func() map[string]any
	// otpUnpair **فكُّ اقتران البوت** — وفارغةٌ لمزوّدٍ لا اقترانَ له.
	otpUnpair func(context.Context) error
	// otpPair **طلبُ رمزِ ربطٍ صريح** — ولا رمزَ بغيره.
	otpPair func()
	// merchant **من يُبلّغ المتاجرَ بالطلبات** — بوتُ واتساب.
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٢٠: «من غير المعقول أن نرسل الطلبات عبر
	//  رسالة SMS — إمّا يدويّاً على واتساب كما هي، أو تلقائيّاً البوت
	//  يرسلها. لا أريد SMS بإرسال الطلبات».)
	//
	// **وكان مُرسِلَ الرسائل النصّيّة** — واسمُ الإعداد
	// `whatsapp.order_template` كان يكذب منذ كُتب.
	//
	// **وواجهةٌ لا نوعٌ بعينه**: البوتُ لا يوجد في التطوير
	// (`OTP_PROVIDER=dev`)، **وحقلٌ يُلزم نوعاً واحداً يجعل التطويرَ
	// يحمل واتساباً لا يحتاجه.**
	merchant MerchantNotifier
	// رسالةُ المتاجر — انظر store_message.go (الفاصلُ والساعةُ قابلان للحقن في الفحوص).
	storeMsgGapFn func() time.Duration
	storeMsgClock func() time.Time
	storeMsgOnce  sync.Once
	storeMsgWake  chan struct{}
	// opsT **ذاكرةُ مراقبة التشغيل** — نافذةُ الحكم وحالُ الانقطاع
	// (قرارُ المالك ٢٠٢٦-١٠-٠٤ — «مراقبة التشغيل»). انظر `ops_health.go`.
	opsT opsTracker
	// roadW **مطابق مسار السائق ع الطرق** — `road_match.go` (طلب المالك ٢٠٢٦-١١-٠٥).
	roadW *roadmatch.Worker
	// errs **عدّادُ أخطاء ٥xx** — والراصدُ يكتبه في الجدول. انظر `monitoring_errors.go`.
	errs errorTracker
	// sec **عدّادُ أحداث الأمان وتنبيهاتُها الفوريّة** — انظر `monitoring_security.go`.
	sec securityTracker
	// mon**ذاكرةُ راصد المنصّة** — ما أُنذر به ومتى، وآخرُ تقريرٍ صباحيّ.
	// انظر `monitoring_watch.go`.
	mon monitorState
	// waChoice **«أيّ واحد؟» معلّق لسلفة الواتساب** — `wa_advance.go`.
	waChoice waAdvanceChoice
	// scan **قراءة صور وتسجيلات الدردشة** — chat_media_scan.go (٢٠٢٦-١١-٢٠).
	scan mediascan.Scanner
	// alertOut **من يكتب للمالك في محادثته مع نفسه** — البوت. **وفارغٌ في
	// التطوير** فتذهب التنبيهاتُ إلى إشعارات اللوحة وحدَها.
	alertOut AlertSender
	// scVerifier **متحقّق تحويلات شام كاش** — فاضي = يدويّ (`shamcash_topup_handlers.go`).
	scVerifier shamcash.Verifier

	// driveFails **دواماتٌ تعثّر قياسُها** — تُنحّى عن رأس الكانس عشرَ دقائق (`drive_sweeper.go`).
	driveFails driveFailures
}

// MerchantNotifier **من يبلّغ متجراً بطلب** — يُرضيه البوت.
//
// **و`Ready` قبل `SendText`**: تُسأل قبل قبول الطلب لا بعده. انظر
// `notify.WhatsAppSender.Ready`.
type MerchantNotifier interface {
	SendText(ctx context.Context, phone, text string) error
	Ready() bool
}

// SetMerchantNotifier يحقن مُبلِّغَ المتاجر (يُنادى مرّة عند الإقلاع).
//
// **وفارغٌ حالٌ مشروعة**: التطويرُ بلا بوت. **فيُفحص عند كلّ نداء** —
// انظر `merchantReady`.
func (s *Server) SetMerchantNotifier(n MerchantNotifier) { s.merchant = n }

// merchantReady **أثمّ قناةٌ تُبلّغ المتجرَ الآن؟**
//
// **ومؤشّرٌ فارغٌ داخل واجهةٍ ليس واجهةً فارغة** — وقع هذا في
// `pricing.RuleFrom` (انظر `settings.Get`)، **فيُفحص الاثنان.**
func (s *Server) merchantReady() bool {
	return s.merchant != nil && s.merchant.Ready()
}

// ══════════════════════════════════════════════════════════════════════
// **مِعراضُ الاختبار — سطرٌ واحدٌ من التبديل، وسلوكٌ لا يتبدّل**
// ══════════════════════════════════════════════════════════════════════
//
// (قرارُ المالك ٢٠٢٦-٠٩-٠٥: BEHAVIOR-PRESERVING TESTABILITY REFACTOR.)
//
// # لماذا لزم
//
// **NewFCM تُبنى من متغيّرات البيئة داخل New نفسِها** — **فلا موضعَ
// يستطيع اختبارٌ أن يضع فيه ناقلاً بديلاً**، و`R23` (سقوطُ الدفع مرّةً
// واحدةً بلا إعادة) **لا يُثبَت أصلاً.**
//
// # وما الذي لم يتبدّل
//
// **الإنتاجُ لا يمرّر خياراً** (`cmd/api` بلا تبديل)، **فالمسارُ الذي يمرّ
// به هو المسارُ نفسُه.**
//
// **ولا رايةَ فشلٍ ولا متغيّرَ بيئةٍ ولا بابَ تصحيحٍ ولا فرعَ اختبارٍ في
// منطق العمل** — **والتبديلُ لا يُبلَغ إلّا بتمرير دالّةٍ من شيفرة Go**،
// وذلك ما لا يقع في إعدادٍ ولا في تشغيل.
//
// **وحارسٌ يُثبت ذلك** — `TestSeam_ProductionWiringUnchanged`.

// Option خيارُ تركيبٍ — **للاختبار وحدَه اليوم.**
type Option func(*options)

type options struct {
	pushTransport push.Transport
	webPush       *push.WebPush
}

// WithWebPush يضع ناقلَ متصفّحٍ مبنيّاً بيد الفحص — **ليقبل عنوانَ مزوّدٍ
// مزيّفٍ محلّيّ.** ولا يُنادى في الإنتاج: الناقلُ هناك من المتغيّرات.
func WithWebPush(w *push.WebPush) Option {
	return func(o *options) { o.webPush = w }
}

// WithPushTransport يضع ناقلَ دفعٍ بديلاً بدل الذي يُبنى من البيئة.
//
// **ولا يُنادى في الإنتاج** — `cmd/api` لا يمرّر خياراً.
func WithPushTransport(t push.Transport) Option {
	return func(o *options) { o.pushTransport = t }
}

// supersedeNoticeDelay **مهلةُ هاتفِ الداخل ليسجّل رمزَه** قبل تحذيرِ «جهازٍ آخر» — انظر
// `push.Unclaimed`. والتطبيقُ يسجّل رمزَه بعد الدخول بثوانٍ.
var supersedeNoticeDelay = 45 * time.Second

func New(cfg *config.Config, logger *slog.Logger, pg *pgxpool.Pool, rdb *redis.Client,
	tokens *auth.TokenIssuer, identitySvc *identity.Service, catalogSvc *catalog.Service,
	settingsStore *settings.Store, walletSvc *wallet.Service, ordersSvc *orders.Service,
	cashboxSvc *cashbox.Service, supportSvc *support.Service, mediaSvc *media.Service,
	hub *realtime.Hub, otpStatus func() map[string]any,
	otpUnpair func(context.Context) error, otpPair func(), opts ...Option) *Server {
	o := options{}
	for _, apply := range opts {
		apply(&o)
	}
	notify := notifications.New(pg, hub, logger)
	// ══════════════════════════════════════════════════════════════════
	// **والدفعُ يُربط إن كان مهيّأً — وإلّا صمتت المنصّةُ ولم تسقط**
	// ══════════════════════════════════════════════════════════════════
	//
	// **مفتاحٌ غائبٌ حالةٌ عاديّة**: جهازُ المطوّر، والمنصّةُ نفسُها حتّى
	// ٢٠٢٦-٠٨-١١. **ومفتاحٌ موجودٌ ومعطوبٌ ليس عاديّاً** — يُصرَّح به،
	// **وسكوتٌ عليه يعني منصّةً تظنّ أنّها تُرسل وهي لا تفعل.**
	//
	// **ولا يُسقط الإقلاعَ أيضاً**: محرّكٌ لا يقلع بسبب إشعاراتٍ أسوأُ من
	// إشعاراتٍ لا تصل. **إنّما يُسجَّل خطأً لا معلومة.**
	// **وناقلُ الدفع يُحقَن أو يُبنى من البيئة** — والافتراضُ هو الثاني.
	//
	// **ولا رايةَ ولا متغيّرَ بيئةٍ ولا فرعَ اختبارٍ في منطق العمل**: من لم
	// يمرّر خياراً مرّ بالمسار نفسِه حرفاً بحرف.
	var transports []push.Transport
	if o.pushTransport != nil {
		transports = append(transports, o.pushTransport)
	} else if fcm, err := push.NewFCM(logger); err != nil {
		logger.Error("الدفع: تعذّرت التهيئة — الإشعاراتُ لن تصل إلى الأجهزة", "error", err)
	} else if fcm != nil {
		transports = append(transports, fcm)
	}
	// **وإشعاراتُ المتصفّح بمفاتيحها** — وبلا مفاتيح تصمت ولا تسقط.
	if o.webPush != nil {
		transports = append(transports, o.webPush)
	} else if wp, err := push.NewWebPushFromEnv(logger); err != nil {
		logger.Error("الدفع: إشعاراتُ المتصفّح لم تُهيَّأ", "error", err)
	} else if wp != nil {
		transports = append(transports, wp)
	}
	pushSvc := push.New(pg, logger, transports...)
	notify.SetPusher(pushAdapter{pushSvc})
	// **إشعارُ أمانِ الإزاحةِ لمرّةٍ واحدة** (Obs 3.1) — حين يُزيح دخولٌ جديدٌ جهازاً
	// من نوعِ العميل نفسِه، تُحذف رموزُه ثمّ يُرسَل إليها إشعارٌ **غيرُ حسّاسٍ** واحد.
	// **يُفصَل السياقُ ولا يُنتظَر** فلا يعرقل الدخولَ ولا يُرجعه إن سقط. حمولةٌ
	// بيانيّةٌ خالصةٌ فيرسمها التطبيقُ في الخلفيّة والمقتول، **ويكتمها في المقدّمة**
	// (`kind=session_superseded`، `RahalPushService`). **ولا يُعاد إدراجُ الرمز.**
	// **جلستا الأدمن في كلّ بيئة** — كانت للتجهيز وحدَه (٢٠٢٦-١٠-٠٣)، **ثمّ قرّرها المالكُ
	// للإنتاج** (٢٠٢٦-١٠-٢١: «اي حساب الادمن نخليه يشتغل على جهازين»).
	identitySvc.SetAdminWebSessions(2)
	// **وعلى التجهيز أربع** (٢٠٢٦-١٠-٢٢) — المالكُ يراجع اللوحة من جهازين وأدواتي تعمل معه،
	// **فلا تطرده جلسةٌ آليّة**. والإنتاجُ يبقى على اثنتين كما قرّر.
	if cfg.Env == "staging" && os.Getenv("RAHALGO_STAGING") == "1" {
		identitySvc.SetAdminWebSessions(4)
	}
	identitySvc.SetLogoutNotifier(func(_ context.Context, tokens []string) {
		go func() {
			// **ويُنتظر قليلاً قبل التحذير** (٢٠٢٦-١٠-١٩) — فإن كان الداخلُ الهاتفَ نفسَه
			// سجّل رمزَه للجلسة الجديدة، **فلا يُقال له «دخلتَ من جهازٍ آخر» وهو هو.**
			time.Sleep(supersedeNoticeDelay)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			tokens := pushSvc.Unclaimed(ctx, tokens)
			if len(tokens) == 0 {
				return
			}
			pushSvc.SendToTokens(ctx, tokens, push.Message{
				Title: "رحال غو",
				Body:  "تم تسجيل خروجك من رحال غو بسبب تسجيل الدخول إلى حسابك من جهاز آخر.",
				Data:  map[string]string{"kind": "session_superseded"},
			})
		}()
	})
	geoSvc := geo.New(cfg.GeocoderURL, rdb, logger)
	osrmClient := routing.New(cfg.OSRMURL)
	// **والمحرّكُ يُختار بالإعداد** — طلبُ المالك ٢٠٢٦-١٠-٠٢: الموتور
	// يدخل كلّ الطرق مو سيارة.
	var routeClient routing.Backend = osrmClient
	// **والطرقُ المسكَّرةُ يتجنّبها Valhalla** (قرارُ المالك ٢٠٢٦-١٠-٢١) — والمصدرُ يُوصَل
	// بعد بناء الخادم (`activeClosures`). وOSRM لا يعرف التجنّب.
	var valhallaClient *routing.Valhalla
	if cfg.RoutingEngine == "valhalla" {
		valhallaClient = routing.NewValhalla(cfg.ValhallaURL)
		routeClient = valhallaClient
	}
	if !routeClient.Enabled() {
		logger.Warn("المسارات: لا محرّك — المسافةُ بخطٍّ مستقيم", "engine", cfg.RoutingEngine)
	} else {
		logger.Info("المسارات: المحرّك", "engine", cfg.RoutingEngine)
	}
	// محرك الطلبات يحتاج الإشعارات (عمولة المندوب) وقد بُني قبلها — نحقنها الآن.
	ordersSvc.SetNotifier(notify)
	// وقواعدَ العمل من اللوحة: اشتراطُ توثيق واتساب قبل الطلب وما يليه.
	ordersSvc.SetSettings(settingsStore)
	// **والقائمةُ تحسب سعرَ البيع من الهامش** — انظر `pricing`.
	catalogSvc.SetSettings(settingsStore)
	srv := &Server{cfg: cfg, logger: logger, pg: pg, rdb: rdb, tokens: tokens,
		identity: identitySvc, catalog: catalogSvc, settings: settingsStore,
		comms:  comms.New(pg),
		wallet: walletSvc, orders: ordersSvc, cashbox: cashboxSvc, support: supportSvc,
		media: mediaSvc, scan: mediascan.FromEnv(), hub: hub, otpStatus: otpStatus, otpUnpair: otpUnpair, otpPair: otpPair,
		notify: notify, push: pushSvc, geo: geoSvc, route: routeClient,
		routeEngine: cfg.RoutingEngine, osrm: osrmClient}
	// **والطلبُ من عدّة متاجر لا يُفتح حتّى تُفرض نسخةُ السائق التي تعرف
	// المحطّات** (٢٠٢٦-١١-٠٥) — **والخادمُ وحدَه يعرف أدنى نسخةٍ نافذة.**
	ordersSvc.SetMultiStopGate(srv.multiStopReady)
	// **رسالةُ الزبون حين تصير أجرتُه أجرةَ منطقته** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — `order_split.go`.
	ordersSvc.SetZoneFeeNotice(srv.zoneFeeNotice)
	// **وتعويضُ الشكوى يدخل طابورَ التعويضات الموحّد** (قرارُ المالك ٢٠٢٦-١٠-٠٤) —
	// لا طلبَ محفظة: صفحةُ التعويضات والموافقاتُ الموحّدة تريانه.
	if supportSvc != nil {
		supportSvc.SetCompensationProposer(complaintCompensationProposer{})
	}
	// **والحوافزُ تعرف الخزينةَ من محرّك الطلبات** — مصدرٌ واحدٌ لمن هي،
	// **ولا تُقرأ مرّتين بطريقتين.**
	srv.incentives = incentives.New(pg, walletSvc, settingsStore, ordersSvc.TreasuryID)
	// **وقائمةُ الألفاظ المسيئة من اللوحة** — تُقرأ عند كلّ نداء، فيُعمل بالتعديل فوراً.
	srv.textguard = textguard.New(func(ctx context.Context) string {
		return settingsStore.GetString(ctx, textguard.SettingKey)
	})
	srv.incentives.SetLogger(logger)
	// **ومكافأةُ الهدف تُدفع عند التسليم** — محرّكُ الطلبات يناديها.
	ordersSvc.SetTargetGranter(srv.incentives)
	// **والخصمُ يُقرأ لحظةَ بناء الطلب** — لا من ذاكرةٍ محمّلة.
	// **ودوامُ المنصّة يُقرأ من موضعٍ واحد** — بابُ الطلب العاديّ
	// **وبابُ المخصَّص والردُّ العامُّ الذي تقرؤه الشاشة.**
	srv.platform = platform.New(pg, settingsStore)
	// **ووقتُ المناطق يُسأل داخلَ معاملةِ الإنشاء** — `ZH`.
	ordersSvc.SetZoneHours(srv.platform)
	srv.offers = offers.New(pg)
	// **ومركزُ الإشعارات يركب محرّكَ الإشعارات القائم** — **ولا ثانيَ له.**
	srv.campaigns = campaigns.New(pg, campaignNotifier{srv.notify})
	srv.campaigns.QuietOf = func(ctx context.Context) campaigns.Quiet {
		return campaigns.Quiet{
			From: int(srv.settings.GetInt(ctx, "notify.quiet_from")),
			To:   int(srv.settings.GetInt(ctx, "notify.quiet_to")),
		}
	}
	// **وخبرُ الوصول يُعاد تقييمُه بمحرّك التوفّر نفسِه** — **ولا
	// حقيقةَ ثانيةٌ للخدمة.**
	srv.campaigns.Serviceable = srv.targetServiceable
	srv.campaigns.LiveOffer = srv.offerIsLive
	srv.campaigns.CapOf = func(ctx context.Context) int {
		return int(srv.settings.GetInt(ctx, "notify.engagement_daily_cap"))
	}
	ordersSvc.SetOffers(srv.offers)
	// **والخريطةُ تُسأل عن زمن الطريق لحظةَ الإسناد والاستلام** — تُلتقط
	// إجابتُها وتُجمَّد، **فلا تُعاد سؤالاً بعد أن يتحرّك السائق.**
	ordersSvc.SetRouter(orderRouter{srv})
	// **ومكافأةُ من دعا** — تُصرف عند أوّل طلبٍ يُسلَّم للمدعوّ.
	srv.referrals = referrals.New(pg, walletSvc, settingsStore, ordersSvc.TreasuryID, notify, logger)
	ordersSvc.SetReferrals(srv.referrals)
	// **و«جوائز رحّال غو»** (قرارُ المالك ٢٠٢٦-١١-٢٣) — رصيدُ الجوائز يُصرف ويُردّ في معاملة الطلب.
	srv.prizes = prizes.New(pg, settingsStore, notify, logger)
	// **و«سلّتك ناطرتك»** (قرارُ المالك ٢٠٢٦-١١-٢٥) — تذكيرُ السلّة المتروكة بعد ساعة.
	srv.cartReminder = cartreminder.New(pg, settingsStore, notify, logger)
	ordersSvc.SetPrizes(srv.prizes)
	// **وكودُ التسليم يصل بالواتساب** — البوتُ يُحقن لاحقاً، فيُسأل عند كلّ نداء.
	ordersSvc.SetWhatsApp(whatsAppText{srv})
	// **وعينُ الأمان على باب الدخول** (مراقبةُ المنصّة — الدفعةُ الثانية) — الهويّةُ
	// تُبلغ المحاولاتِ الغلطَ والقفلَ وحدَّ الرموز. انظر `monitoring_security.go`.
	if identitySvc != nil {
		identitySvc.SetSecurityHook(srv.noteIdentitySecurity)
	}
	if valhallaClient != nil {
		valhallaClient.SetExcluder(srv.activeClosures)
	}
	return srv
}

// ══════════════════════════════════════════════════════════════════════
//
//	**عقدُ CORS — قائمةٌ واحدةٌ يقرؤها الموجّهُ وحارسُه**
//
// ══════════════════════════════════════════════════════════════════════
//
// **وحارسٌ يقرأ نسخةً ثانيةً لا يحرس الأولى.** فتُعلَن هنا مرّةً،
// ويسألها `TestCORS_WebClientHeadersAreAllowed` بفحصٍ مبدئيٍّ حقيقيّ.
var (
	corsMethods = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

	// corsAllowedHeaders **ترويساتُ الطلب المأذونُ بها.**
	//
	// **وترويسةٌ يرسلها الويبُ ولا تُعلَن هنا تُحجب في المتصفّح قبل أن
	// تُرسَل** — **ولا يظهر ذلك على التجهيز لأنّه أصلٌ واحد.**
	corsAllowedHeaders = []string{
		"Accept", "Authorization", "Content-Type",
		"X-Request-ID", "X-RahalGo-Client", "X-Step-Up",
		// **ومفتاحُ عدمِ التكرار يرسله الويبُ في طلب حركة المحفظة** (قرارُ المالك ٢٠٢٦-١٠-٠٤)
		// — قِيس في متصفّحٍ عبر أصلين: كان الطلبُ يُحجب قبل أن يُرسَل.
		"Idempotency-Key",
	}
)

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	// **وعدّادُ ٥xx قبل `Recoverer`** — فالذعرُ الذي يصير ٥٠٠ يُعدّ أيضاً.
	// انظر `monitoring_errors.go` (مراقبةُ المنصّة ٢٠٢٦-١٠-٠٩).
	r.Use(s.countErrors)
	r.Use(middleware.Recoverer)
	// **وترويساتُ الأمان على كلّ ردّ** — قبل التوجيه، فتشمل الوسائطَ
	// والصحّةَ كما تشمل الواجهة. (انظر security_headers.go.)
	r.Use(securityHeaders)
	// **المهلةُ لكل طلبٍ إلّا قناة البثّ.**
	//
	// كانت تلفّ `/ws` معها، فتُلغي سياقَ الطلب بعد ثلاثين ثانية — و`handleWS`
	// يقرأ `<-ctx.Done()` فينصرف. **فكانت كلُّ شاشةٍ في المنصة تموت بثّياً بعد
	// نصف دقيقة من فتحها**: العمليات والمتجر والزبون والسائق.
	//
	// ولم يشتكِ شيء. الشاشةُ تبقى معروضةً بآخر ما جلبت، **والجمودُ يبدو هدوءاً**
	// — حتى يُحدّث أحدٌ الصفحةَ فيرى ما فاته.
	//
	// وأثرُه كان في السجلّ طوال الوقت: `WriteHeader on hijacked connection` —
	// الوسيطُ يحاول كتابة 504 على اتصالٍ خطفه WebSocket. **رسالةٌ قيلت ولم
	// تُقرأ.**
	// ══════════════════════════════════════════════════════════════════
	// **ونقاطُ الرفع تُعفى — مهلةُ الطلب تشمل زمنَ الرفع نفسِه**
	// ══════════════════════════════════════════════════════════════════
	//
	// (شكوى المالك ٢٠٢٦-٠٨-١٥ على الخادم الجديد: «حدث خطأٌ غير متوقّع»
	//  عند رفع خلفيّة الموقع وصورة الحساب.)
	//
	// **والسجلُّ يقول `context deadline exceeded`** — لا «قرصٌ ممتلئ»
	// ولا «صلاحيّة»: **المهلةُ نفسُها انقضت.**
	//
	// **وثلاثون ثانيةً تُقاس من أوّل بايتٍ يصل** — لا من لحظة اكتمال
	// الجسد. **فصورةٌ بأربعة ميغا على وصلةٍ بطيئة تستهلكها في الرفع
	// وحدَه**، ثمّ يُقتل الطلبُ قبل أن تُعالَج الصورة.
	//
	// **وهي تحمي من معالجٍ يعلق، لا من زبونٍ يرفع** — وحدُّ الحجم
	// (`MaxBytesReader`) هو حارسُ الرفع، وقد وُضع.
	// **والقاعدةُ المتوقّفةُ يُقال عنها فوراً** — db_watch.go (اختبارُ التحمّل ٢٠٢٦-١٠-٠٩).
	r.Use(dbGate)
	r.Use(exceptPaths(middleware.Timeout(30*time.Second),
		"/api/v1/ws",
		// **وما بدأ بنجمةٍ يُطابَق بذيله** — لأنّ في مسار الإثبات
		// معرّفَ طلبٍ لا يُعرف مسبقاً.
		"*/media", "*/proof", "*/app-file", "*/avatar",
	))
	// **ونوعُ العميل يُقرأ مرّةً هنا** — فتراه كلُّ نقطةٍ تُصدر جلسة
	// بلا أن تسأل عنه. (انظر `identity/client_kind.go`.)
	r.Use(clientKind)
	// **وبوّابةُ التحديث بعد معرفة نوع العميل** — تحتاج رأسَه. انظر
	// `min_version.go`.
	r.Use(s.minVersion)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: s.allowedOrigins(),
		AllowedMethods: corsMethods,
		// **و`X-RahalGo-Client` في المسموح** — ترويسةٌ غيرُ معلَنةٍ يرفضها
		// المتصفّحُ في الفحص المبدئيّ، **فيسقط النداءُ قبل أن يصل.**
		// (والتطبيقُ لا يمرّ بـCORS، لكنّ الويبَ قد يُصرّح بنفسه يوماً.)
		//
		// **و`X-Step-Up` نُسيت** — **وهذا التعليقُ نفسُه كان مكتوباً فوقها
		// ولم يُقرأ.** (عطبُ إنتاجِ ٢٠٢٦-٠٩-١٢.)
		//
		// **والإنتاجُ عبرَ أصلين**: الموقعُ `rahalgo.com` والمحرّكُ
		// `api.rahalgo.com`. **فالنداءُ المُعادُ بإثبات التأكيد يحمل
		// ترويسةً مخصَّصةً**، فردَّ الفحصُ المبدئيُّ ٢٠٠ بلا إذنٍ **فحجب
		// المتصفّحُ الإعادةَ قبل إرسالها** — **ومنحتانِ صدرتا ولم
		// تُستهلكا.**
		//
		// **والتجهيزُ أصلٌ واحدٌ فلا CORS فيه** — **فصنفُ العطب هذا غيرُ
		// مرئيٍّ عليه**، ويحرسه `TestCORS*` بفحصٍ مبدئيٍّ صريح.
		AllowedHeaders:   corsAllowedHeaders,
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", s.handleHealth)

	// الوسائط المرفوعة (صور عامة بأسماء uuid) — تخزين مؤقت طويل
	r.Handle("/media/*", http.StripPrefix("/media/", s.media.FileServer()))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/ws", s.handleWS)

		r.Route("/auth", func(r chi.Router) {
			r.Post("/otp/request", s.handleOTPRequest)
			r.Post("/otp/verify", s.handleOTPVerify)
			r.Post("/login", s.handlePasswordLogin)
			r.Post("/refresh", s.handleRefresh)
			// **التطبيقُ يُبلغ قبل أن يُخرج صاحبَه** (قرارُ المالك ٢٠٢٦-١٠-٢١) — بلا توثيق.
			r.Post("/client-report", s.handleClientLogoutReport)
			r.Post("/logout", s.handleLogout)
			r.Post("/sso", s.handleSSO) // استبدال رمز التسليم بجلسة (عام)
			r.Post("/password/reset/request", s.handleResetRequest)
			// **والتحقّقُ من رمز الاستعادة قبل نموذج الكلمة الجديدة.**
			r.Post("/password/reset/verify", s.handleResetVerify)
			r.Post("/password/reset/confirm", s.handleResetConfirm)
			r.Post("/signup/request", s.handleSignupRequest) // إنشاء حساب زبون فقط
			// **والتحقّقُ من الرمز قبل النموذج** — لا يستهلكه ولا يُنشئ شيئاً.
			r.Post("/signup/verify", s.handleSignupVerify)
			r.Post("/signup/confirm", s.handleSignupConfirm)

			// ══════════════════════════════════════════════════════════
			// **تذكرةُ واتساب — والزبونُ يبدأ المحادثة**
			// ══════════════════════════════════════════════════════════
			//
			// (قرارُ المالك 2026-08-25 بعد أن قُيّد رقمُ المنصّة مرّتين.)
			//
			// **وعامّةٌ لأنّها قبل الجلسة** — من نسي كلمةَ مروره لا
			// توكن له. **ولا تكشف شيئاً**: تردّ وسماً عشوائيّاً ورابطاً،
			// **ولا تقول أللرقم حسابٌ أم لا.**
			r.Post("/wa/ticket", s.handleWATicket)

			// ══════════════════════════════════════════════════════════
			// **رمزُ الأدمن — خطوةٌ ثانيةٌ عامّةٌ لأنّها قبل الجلسة**
			// ══════════════════════════════════════════════════════════
			//
			// (قرارُ المالك ٢٠٢٦-٠٨-١٠: «رمزُ دخولٍ ثانٍ من ٤ أرقام… فقط
			//  للأدمن، لأنّه بنفس اللوحة تحسّباً للاختراق».)
			//
			// **ولا حارسَ جلسةٍ عليها** — من يبلغها لم تُصدَر له جلسةٌ بعد.
			// **وحارسُها التحدّي**: رمزٌ عشوائيٌّ يعرف صاحبَه، يعيش خمسَ
			// دقائقَ ويُستهلك مرّة، **ولا يُمنَح إلّا لمن عرف كلمةَ المرور.**
			r.Post("/pin", s.handlePinVerify)
			r.Post("/pin/setup", s.handlePinSetup)

			r.Group(func(r chi.Router) {
				r.Use(s.RequireAuth)
				// **وتبديلُ الرمز واستعادتُه من داخل الجلسة** — يبدّله صاحبُه
				// وهو داخل، **ولا يُبدَّل بلا القديم.**
				r.Get("/pin/state", s.handlePinState)
				r.Post("/pin/change", s.handlePinChange)
				r.Post("/pin/reset/request", s.handlePinResetRequest)
				r.Post("/pin/reset/confirm", s.handlePinResetConfirm)
				r.Get("/me", s.handleMe)
				// ══════════════════════════════════════════════════
				// **وقدراتُ صاحب الجلسة — لبابِ القائمة** (٢٠٢٦-٠٩-١٢)
				// ══════════════════════════════════════════════════
				//
				// **وكانت القائمةُ تُبوَّب بأسماء الأدوار** (`roles:
				// ["admin"]`) — **فدورٌ جديدٌ يحمل قدرةً لا يرى بابَها**
				// حتّى يُكتب اسمُه في الواجهة. **وذاك `ADG-1` في العرض:
				// حقيقةٌ ثانيةٌ في العميل تفترق يوماً.**
				//
				// **ولا يكشف للفاعل إلّا ما يملكه هو** — والخادمُ يحسبه
				// في كلّ نداءٍ أصلاً (`capabilitiesFrom`)، **وسابقتُه
				// خريطةُ العمليات تردّ `perms` منذ دورات.**
				//
				// **وإخفاءُ بندٍ لطفٌ بالعين لا حراسة** — والحدُّ في
				// جدول السياسة كما كان.
				r.Get("/capabilities", s.handleMyCapabilities)
				// **وأبوابُ الحساب الشخصيّة مغلقةٌ على موظّف المتجر** (٢٠٢٦-١٠-٢٠، `notStaff`).
				r.Post("/password", s.notStaff(s.handleSetPassword))
				r.Get("/my-logins", s.handleMyLogins)
				// **رمزُ دعوته ورابطُه** — ومن جلب يُكافأ.
				r.Get("/referral", s.handleMyReferral)
				r.Post("/handoff", s.notStaff(s.handleHandoff)) // إنشاء رمز تسليم SSO
				r.Post("/phone/request", s.notStaff(s.handlePhoneChangeRequest))
				r.Post("/phone/confirm", s.notStaff(s.handlePhoneChangeConfirm))
				// توثيق رقم واتساب — قناة التواصل، لا هوية الدخول
				r.Post("/whatsapp/request", s.notStaff(s.handleWhatsAppVerifyRequest))
				r.Post("/whatsapp/confirm", s.notStaff(s.handleWhatsAppVerifyConfirm))
				// حذف الحساب — بتأكيد رمز على هاتف صاحبه
				r.Post("/account/delete/request", s.notStaff(s.handleDeleteAccountRequest))
				r.Post("/account/delete/confirm", s.notStaff(s.handleDeleteAccountConfirm))
			})
		})

		// ══════════════════════════════════════════════════════════
		// **واجهةُ التصفّح — وبابُها وضعُ الإطلاق** (٢٠٢٦-٠٩-١٣)
		// ══════════════════════════════════════════════════════════
		//
		// **والمنصّةُ تُنزَّل قبل أن تُفتح السوق**: **يُسجّل الناسُ
		// ويدخلون**، **والتصفّحُ يُفتح حين يكون فيه ما يُتصفَّح.**
		//
		// **ولا يُحرَس معها ما يحتاجه التطبيقُ ليقول الحال**: هويّةُ
		// المنصّة والبيئةُ والمدنُ والتنزيلُ تبقى مفتوحة — **وإلّا لم
		// يستطع أن يعرض رسالةَ الإطلاق أصلاً.**
		//
		// **والعروضُ عامّةٌ كالتصفّح** — تُرى قبل الدخول، **ومن رأى عرضاً سجّل.**
		r.Group(func(r chi.Router) {
			r.Use(s.launchGate(launchCustomerBrowse))
			r.Get("/public/offers", s.handlePublicOffers)
			r.Get("/public/home", s.handlePublicHome)
		})
		// **هويّةُ المنصة** — خفيفةٌ ومفتوحة، تناديها الخمسةُ وشاشةُ الدخول.
		r.Get("/public/platform", s.handlePublicPlatform)
		// **ومفتاحُ إشعارات المتصفّح العامّ** — يقرؤه المتصفّحُ ليشترك، ولا سرَّ فيه.
		r.Get("/public/webpush-key", s.handleWebPushKey)
		// **وأسلوبُ الخريطة** — يقرؤه العارضُ والمنزِّلُ معاً.
		r.Get("/public/map-style.json", s.handleMapStyle)
		// **وبلاطاتُها من وسيطنا** — map_tiles.go (٢٠٢٦-١٠-٠٩).
		r.Get("/public/tiles/{z}/{x}/{y}", s.handleMapTile)
		// ══════════════════════════════════════════════════════════
		// **هويّةُ البيئة — `P-0` البند ٥**
		// ══════════════════════════════════════════════════════════
		//
		// **وعامّةٌ بلا توكن**: **من يفتح لوحةَ التجهيز يحتاج أن يعرف
		// أنّها التجهيزُ قبل أن يسجّل دخوله**، **ومن جرّب على الإنتاج
		// ظانّاً أنّه التجهيز لا ينفعه بابٌ يحتاج حساباً.**
		//
		// **ولا سرَّ فيها** — اسمُ بيئةٍ والتزامٌ وهجرة.
		r.Get("/public/identity", s.handleIdentity)
		// ══════════════════════════════════════════════════════════════
		// **بابُ جلسةِ QA — على التجهيز وحدَه** (`qa_staging.go`)
		// ══════════════════════════════════════════════════════════════
		//
		// **لا يُسجَّل أصلاً في غير التجهيز** — فلا وجودَ له في الإنتاج.
		// (وحارسٌ ثانٍ في المعالِج نفسِه.) يُمكّن الاختبارَ الآليَّ الحيَّ
		// من جلسةِ زبونٍ بلا OTP يدويّ.
		if s.qaStagingEnabled() {
			// **ورمزُ أرقام التصوير لا يُرسَل** — qa_reconcile.go `qaVideoPhones`.
			s.identity.SetQANoSend(qaIsVideoPhone)
			r.Post("/qa/session", s.handleQAStagingSession)
			r.Post("/qa/revoke", s.handleQAStagingRevoke)
			r.Post("/qa/setting", s.handleQAStagingSetting)
			r.Post("/qa/seed", s.handleQAStagingSeed)
			r.Get("/qa/reconcile", s.handleQAStagingReconcile)
			// **أدواتُ شهادة عقد الطلب المخصَّص** (Batch 2, staging-only) — qa_custom.go.
			r.Post("/qa/custom-fee-policy", s.handleQACustomFeePolicy)
			r.Post("/qa/driver-session", s.handleQACustomDriverSession)
			r.Post("/qa/custom-agree", s.handleQACustomAgree)
			r.Post("/qa/custom-override", s.handleQACustomOverride)
			r.Post("/qa/custom-cleanup", s.handleQACustomCleanup)
			// ── جسرُ شاهدِ فهرس القِسم (Batch 5، Customer Final) ──────────────
			//
			// **يمرّ بمعالِجاتِ الأدمن الحقيقيّةِ عينِها ووسيطِ `announceWrites`
			// عينِه** — نفسُ التحقّقِ، نفسُ الحفظِ، نفسُ نشرِ `TopicCatalog` —
			// **لا تطبيقٌ ثانٍ ولا SQL خامّ**. يُخطّي حرّاسَ الأدمن (القدرة/الخطوة)
			// وحدَها، فالمسارُ الطافرُ هو مسارُ الإنتاجِ إلّا التخويلَ. **staging-only**
			// (المسارُ غيرُ مسجَّلٍ في الإنتاج ⇒ 404).
			r.Group(func(r chi.Router) {
				r.Use(s.announceWrites)
				r.Post("/qa/catalog/sections", s.handleCreatePlatformSection)
				r.Patch("/qa/catalog/sections/{id}", s.handleUpdatePlatformSection)
				r.Delete("/qa/catalog/sections/{id}", s.handleDeletePlatformSection)
			})
			// ── جسورُ شهادةِ تطبيق المندوب الحيّة (Rep E2E، staging-only) ──────
			//
			// **جلسةُ مندوبٍ** تُصدر توكنَ مندوب (دور `sales`) عبر مسار الهويّة
			// الحقيقيّ. **وأفعالُ الأدمن** تمرّ بالمعالِجات الإنتاجيّة عينِها خلف
			// `qaAdminActor` الذي يحقن أدمنَ QA فاعلاً (بلا إصدار توكن أدمن) و
			// `announceWrites` للبثّ — **لا منطقَ عملٍ بديلٌ ولا SQL خامّ، والتخويلُ
			// وحدَه هو المُخطَّى**. غيرُ مسجَّلةٍ في الإنتاج ⇒ ٤٠٤.
			r.Post("/qa/rep-session", s.handleQARepSession)
			r.Group(func(r chi.Router) {
				r.Use(s.announceWrites)
				r.Use(s.qaAdminActor)
				r.Post("/qa/leads/{id}/status", s.handleAdminLeadStatus) // تحويلُ المرشَّح ⇒ متجر
				r.Post("/qa/payouts/{id}/decide", s.handleDecidePayout)  // قرارُ السحب
				r.Patch("/qa/users/{id}", s.handleAdminUpdateUser)       // إيقاف/تفعيل المندوب
				r.Patch("/qa/merchants/{id}", s.handleUpdateMerchant)    // نقلُ المتجر بين مندوبَين (بسبب)
				r.Post("/qa/app-file", s.handleUploadAppFile)            // نشرُ أثرِ التطبيق (APK) عبر معالِج الرفع الحقيقيّ — ?key=release.rep.apk
				r.Post("/qa/shamcash-account", s.qaShamcashAccount)      // حسابُ شام كاش على التجهيز (اسم/رقم/باركود) — القيمُ من الطلب لا من الشيفرة
			})
			// ── جسرُ شهادةِ النموذج ٢ الحيّة (موافقةُ المالك ٢٠٢٦-١١-١٠، `qa_money_model2.go`) ──
			//
			// **أفعالُ المكتب الحقيقيّة على طلب QA وحدَه** (`qaOrderScope` ⇒ ٤٠٣ لغيره) خلف
			// `qaAdminActor` و`qaAdminAllCaps` — **المعالِجاتُ الإنتاجيّةُ عينُها والتخويلُ وحدَه
			// المُخطّى**. **وقراءةُ المال قراءةٌ محضة.** غيرُ مسجَّلةٍ في الإنتاج ⇒ ٤٠٤.
			r.Get("/qa/money", s.handleQAMoneyReadback)
			r.Group(func(r chi.Router) {
				r.Use(s.announceWrites)
				r.Use(s.qaAdminActor)
				r.Use(s.qaAdminAllCaps)
				r.With(s.qaOrderScope).Get("/qa/orders/{id}/chat", s.handleAdminOrderChat)                           // chat scan witness (2026-11-20)
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/transition", s.qaOrderTransition)                       // الاسترجاعُ بعد التسليم
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/door-resolution", s.handleDoorResolution)               // الفشلُ عند الباب
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/goods", s.handleGoods)                                  // مصيرُ البضاعة بعد الفشل
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/stuck-goods", s.handleStuckGoodsDecision)               // «مصاري الكابتن عالقة»
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/edit", s.handleOrderEdit)                               // تعديلُ المكتب
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/edit-request/approve", s.handleAdminApproveEditRequest) // موافقةُ طلب تعديل الكابتن
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/edit-request/reject", s.handleAdminRejectEditRequest)   // رفضُه
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/proof-exception", s.handleAuthorizeProofException)      // إذنُ التسليم بلا صورة
				r.With(s.qaOrderScope).Post("/qa/orders/{id}/partner", s.handleLinkPartner)                          // ربطُ المشتريات بمتجرٍ تابع
				r.Post("/qa/whatsapp-orders", s.qaWhatsAppGuard(s.idempotent(s.handleCreateWhatsAppOrder)))          // طلبُ واتساب لرقم QA ومتجر QA
				r.With(s.qaDriverScope).Post("/qa/drivers/{id}/settle", s.idempotent(s.handleDriverSettle))          // تسليمُ صندوق سائق QA
			})
			s.logger.Warn("QA staging endpoints ENABLED — staging only (POST /api/v1/qa/session, /qa/revoke, /qa/setting, /qa/seed, /qa/catalog/sections, /qa/rep-session, /qa/leads/{id}/status, /qa/payouts/{id}/decide, /qa/users/{id}, /qa/merchants/{id}, /qa/orders/{id}/*, /qa/whatsapp-orders, /qa/drivers/{id}/settle; GET /qa/reconcile, /qa/money)")
		}
		// **وتنزيلُ التطبيق عامٌّ** — يُضغط قبل أن يكون هناك حساب.
		r.Get("/public/app", s.handleDownloadApp)
		// ── مركزُ التنزيل الرسميّ — عامٌّ بلا توثيق (`DLC`) ──────────
		r.Get("/public/releases", s.handleReleases)
		r.Get("/public/app/{key}", s.handleDownloadAppByKey)
		// **وزيارةُ الموقع تُعدّ** — مرّةً في اليوم للشخص (`site_stats.go`).
		r.Post("/public/visit", s.handlePublicVisit)
		// **ساعي الأمين برمزه** — بلا جلسة، والرمزُ يدلّ على المتجر (٢٠٢٦-١٠-١٩).
		r.Post("/public/price-sync", s.handlePriceSyncAgent)
		r.Get("/public/price-sync/poll", s.handlePriceSyncPoll)
		r.Post("/public/price-sync/poll", s.handlePriceSyncPollV2)
		r.Post("/public/price-sync/schema", s.handlePriceSyncSchema)
		r.Get("/public/price-sync/agent", s.handlePriceSyncAgentBinary)
		r.Post("/public/price-sync/file", s.handlePriceSyncAgentFile)
		r.Get("/public/zone", s.handlePublicZone)
		// **وحالُ الإتاحة قبل السلّة** — انظر `quote_handlers.go`.
		r.Get("/public/availability", s.handlePublicAvailability)
		// **هويّةُ المنصة للشروط والخصوصية** — عامّةٌ لأنّ من يقرؤها قد لا
		// يكون دخل بعد، **ومن سُئل أن يوافق قبل أن يقرأ لم يوافق.**
		r.Get("/public/banners", s.handlePublicBanners)
		r.Get("/public/contact", s.handlePublicContact)
		// **تسعيرةُ السلّة قبل الطلب** — رقمٌ يتغيّر أمام العين يُقبل، ورقمٌ
		// يظهر عند الدفع يُراجَع. (انظر `quote_handlers.go`)
		r.Post("/public/quote", s.handleQuote)
		// **وأجرةُ الطلب الخاصّ لنقطة التسليم قبل الطلب** (٢٠٢٦-١٢-٠٧) — أجرةُ المنطقة إن وجبت.
		r.Get("/public/custom-fee", s.handlePublicCustomFee)
		// البحث عام كالتصفّح — من يشتهي صنفاً لا يعرف اسم المتجر الذي يصنعه
		// **التصفّحُ بالأصناف لا بالمتاجر** — الزبونُ يشتهي شاورما ولا يعرف
		// من يصنع أفضلَها. (انظر `sections_handlers.go`)
		// **ومدنُ المنصّة** — يقرؤها التطبيقُ ليقول «أنت تتسوّق في…»
		// **ويُبدّلها من زار مدينةً أخرى.** (انظر `city_handlers.go`.)
		r.Get("/public/cities", s.handlePublicCities)
		// ══════════════════════════════════════════════════════════
		// **وتقسيمُ سوريا — يُقرأ في نموذج تسجيل المتجر**
		// ══════════════════════════════════════════════════════════
		//
		// **وعامّةٌ بلا حساب**: النموذجُ يُملأ قبل أن يسجّل أحد،
		// **ولو طُلب توكنٌ لَوقف من جاء يفتح متجرَه عند أوّل حقل.**
		//
		// **والمناطقُ تُجلب بمحافظتها لا كلُّها دفعةً** — ثلاثٌ
		// وستّون اليومَ وقد تصير مئتين. (انظر `geo_handlers.go`.)
		r.Get("/public/governorates", s.handlePublicGovernorates)
		r.Get("/public/districts", s.handlePublicDistricts)
		r.Get("/public/sections", s.handlePublicSections)
		r.Get("/public/sections/{id}/items", s.handlePublicSectionItems)
		r.Get("/public/items", s.handlePublicAllItems)
		// **وبطاقةُ الصنف من التصفّح** — بابُها بابُه.
		r.With(s.launchGate(launchCustomerBrowse)).
			Get("/public/items/{id}", s.handlePublicItem)
		// **وصفحةُ المتجر** — رأسُه وأصنافُه بأقسام المنصّة (٢٠٢٦-١٠-١٨،
		// `stores_public.go`). **وبابُها بابُ التصفّح.**
		r.With(s.launchGate(launchCustomerBrowse)).
			Get("/public/stores/{id}", s.handlePublicStore)
		// **And the same page in parts** (owner 2026-11-07) — header and section counts, then
		// keyset pages per section or search. The full page above stays for old app versions.
		r.With(s.launchGate(launchCustomerBrowse)).
			Get("/public/stores/{id}/summary", s.handlePublicStoreSummary)
		r.With(s.launchGate(launchCustomerBrowse)).
			Get("/public/stores/{id}/items", s.handlePublicStoreItems)
		// **«يُطلب معه»** — مشروبٌ ومقبّلاتٌ تُعرض على من ملأ سلّته.
		// (طلبُ المالك ٢٠٢٦-٠٨-٢٢. انظر `suggest_handlers.go`.)
		r.Get("/public/suggest", s.handleSuggestWith)
		// **متاجرُنا نقاطٌ على الخريطة** (قرارُ المالك ٢٠٢٦-١٠-٢١) — الجديدُ يظهر وحدَه.
		r.Get("/public/map/stores", s.handlePublicMapStores)
		// **ومعالمُ الخريطة** (٢٠٢٦-١١-٠٣) — مساجدُ ومستشفياتٌ ومدارسُ… بمفردات البلاطة، `map_landmarks.go`.
		r.Get("/public/map/landmarks", s.handlePublicMapLandmarks)
		// **وأسماءُ الأحياء والشوارع المُقرَّة من عناوين الزبائن** (٢٠٢٦-١١-٠٣) — `map_areas.go`.
		r.Get("/public/map/areas", s.handlePublicMapAreas)
		r.Get("/public/search/items", s.handleSearchItems)
		r.Get("/public/search", s.handlePublicSearch)
		// ══════════════════════════════════════════════════════════
		// **ورُفع بابُ الانضمام العامّ** — `JOIN-0`، ٢٠٢٦-٠٩-٣٠
		// ══════════════════════════════════════════════════════════
		//
		// **قرارُ المالك نصّاً**: «رابط الدعوة ما له أساس، لأنّ المندوب
		// هو يفتح حساب ما يبعث رابط، والمتجر أساساً ما يصير يفتح حسابه
		// لحاله… احذفه ما له داعي، ما يلزمنا أبداً».
		//
		// **وكانا `GET /public/invite` و`POST /public/join`** — قناةٌ
		// ثانيةٌ للاستقطاب: المندوبُ يبعث رابطَه، وصاحبُ المتجر يملأ
		// النموذجَ بنفسه، **فيصل الطلبُ إلى `merchant_leads` نفسِه**
		// وتوافق عليه الإدارةُ كما توافق على ما يسجّله المندوب.
		//
		// **ولم تكن تُنشئ حساباً** — بل طلباً معلّقاً. **لكنّها بابُ
		// كتابةٍ عامٌّ على الإنترنت بلا حساب**، حارسُه حدُّ معدّلٍ
		// بالعنوان وحدَه. **وبابٌ لا يُستعمَل سطحُ هجومٍ بلا مقابل.**
		//
		// **ورمزُ الدعوة نفسُه يبقى** (`users.invite_code`) — **تقرؤه
		// إحالاتُ الزبائن** (`internal/referrals`): زبونٌ يدعو زبوناً
		// فيأخذان مكافأة. **وحذفُ العمود يكسر ما لم يُطلَب حذفُه.**
		//
		// **ومسارُ المندوب في التطبيق باقٍ كما هو** — `POST /rep/leads`
		// بحسابه وتخويله، **وهو الطريقُ الوحيدُ اليوم.**
		// ══════════════════════════════════════════════════════════
		// **«اطلب تغطية منطقتي»**
		// ══════════════════════════════════════════════════════════
		//
		// **وعامٌّ بلا حساب**: من فتح التطبيقَ فوجد أنّنا لا نصله
		// **قد لا يكون سجّل بعد** — **ورفضُ طلبه يمحو أصدقَ إشارةِ
		// طلبٍ عندنا.** (انظر `opsmap/requests.go`.)
		r.Post("/public/coverage-request", s.handleCoverageRequestCreate)
		// **وحجزُ الدعوة برقم الصديق** (قرارُ المالك ٢٠٢٦-١٠-٠٥) — صفحةُ
		// الدعوة الساكنة تناديه، **فلا يُنسخ رمز.** انظر `referral_handlers.go`.
		r.Post("/public/invite/claim", s.handleInviteClaim)
		// **وصفحةُ «أرسل موقعي» للمستلِم** (٢٠٢٦-١٠-٢٩) — برمزٍ لمرّةٍ واحدة،
		// ولا تكشف إلّا اسمَ المتجر. انظر `recipient_location.go`.
		r.Get("/public/location-requests/{token}", s.handlePublicLocationRequest)
		r.Post("/public/location-requests/{token}", s.handlePublicSubmitLocation)
		// **ورأيُ الزبون بعد التسليم** (٢٠٢٦-١١-٠٤) — برمزٍ لمرّةٍ واحدة. انظر `order_feedback.go`.
		r.Get("/public/feedback-requests/{token}", s.handlePublicFeedbackRequest)
		r.Post("/public/feedback-requests/{token}", s.handlePublicSubmitFeedback)

		// ══════════════════════════════════════════════════════════
		// **ونيّةُ التوسّع تُسجَّل بعد أن يُعيد الخادمُ الحكم** (`CR`)
		// ══════════════════════════════════════════════════════════
		//
		// **ولا سببَ يُصدَّق من عميل** — **وعميلٌ معدَّلٌ يلوّث دفترَ
		// الطلب بإشاراتٍ كاذبةٍ يُبنى عليها قرارُ توسّع.**
		//
		// **وبحسابٍ لا بلا حساب** — **والتفرّدُ يحتاج هويّةً**:
		// **ومن لا حساب له تُعَدّ ضغطاتُه العشرُ عشرَ إشاراتٍ فيتضخّم
		// دفترُ الطلب كذباً.**
		//
		// **ولا تُخترَع بصمةُ جهازٍ لتُفرِّد المجهول** (نهيُ المالك) —
		// **والزرُّ يُعرَض للضيف ويطلب الدخولَ عند الضغط.**
		//
		// **والبابُ القديمُ فوقَه يبقى للمجهول** — قرارُ ٠١٢٧.

		// نقاط الزبون — الطلب حصراً من هنا (قرار 18)
		r.Group(func(r chi.Router) {
			r.Use(s.RequireAuth)
			// **حاقنُ الأعطال — بعد المصادقة ليعرف صاحبَ الطلب** (QA فقط،
			// على التجهيز؛ يمرّ بلا أثرٍ في الإنتاج). انظر `qa_fault.go`.
			r.Use(s.qaFaultMW)
			// **ونيّةُ التوسّع بحساب** — انظر أعلاه.
			r.Post("/demand", s.handleDemandSignal)
			// **ومحميٌّ من الإعادة** — انظر `idempotency.go`. **أهمُّ فعلٍ
			// في تطبيق الزبون**: ضغطةٌ على شبكةٍ سيّئة تُنشئ طلبين وخصمين.
			r.Post("/orders", s.idempotent(s.handleCustomerCreateOrder))
			// **والطلبُ الخاصّ** — ما ليس في المنصّة. (قرارُ المالك ٢٠٢٦-٠٨-٠٩.)
			//
			// ══════════════════════════════════════════════════════════
			// **ومحميٌّ من الإعادة كأخيه**
			// ══════════════════════════════════════════════════════════
			//
			// (تدقيقُ الإطلاق ٢٠٢٦-٠٨-١٩ — BUG-002.)
			//
			// **وكان مكشوفاً وحدَه**: `/orders` ملفوفةٌ منذ بُنيت وهذه
			// لا. **وبابان لفعلٍ واحدٍ أحدُهما محروسٌ والآخرُ لا** —
			// وهي عائلةُ الخلل نفسُها: قاعدةٌ تُطبَّق في موضعٍ وتُنسى
			// في مثله.
			//
			// **وأشدُّ من أخيه**: لا حمايةَ في الخادم ولا في التطبيق،
			// **فضغطتان على شبكةٍ سيّئةٍ تُنشئان طلبين** يذهب فيهما
			// سائقان إلى بابٍ واحد.
			r.Post("/orders/custom", s.idempotent(s.handleCreateCustomOrder))
			// **الزبونُ يؤكّد عرضَ الطلب المخصَّص ويختار الدفع** — Batch 2a:
			// **يُقفَل السعرُ قبل أن يبدأ السائقُ الشراء.**
			r.Post("/orders/{id}/confirm-quote", s.handleConfirmQuote)
			// **«التوصيل من المحفظة والباقي كاش» أو «الكل» أو كاش** (قرارُ المالك ٢٠٢٦-١١-٠٩) —
			// يتبدّل حتّى يوصل الكابتن للباب. **ومحميٌّ من الإعادة** كأبواب المال.
			r.Post("/orders/{id}/wallet-scope", s.idempotent(s.handleChangeWalletScope))
			// **«موقعك الصح هون؟»** — بعد أن حفظ السائقُ بابَ بنايته (٢٠٢٦-١٠-٢١).
			r.Post("/orders/{id}/accept-dropoff-fix", s.handleAcceptDropoffSuggestion)
			r.Delete("/orders/{id}/accept-dropoff-fix", s.handleDismissDropoffSuggestion)
			// **ويرفض السعرَ الجديدَ إن رفعه المكتب** (قرارُ المالك ٢٠٢٦-١٠-١٥) — الطلبُ
			// يبقى حيث هو، **والمكتبُ يرى العلامةَ ويقرّر.**
			r.Post("/orders/{id}/reject-quote", s.handleRejectQuote)
			// **«اطلب الموقع منه» في الأمانة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كـ«إحضار» المتجر:
			// يصل صاحبَ الأمانة رابطُ `/loc/<رمز>`، **ونقطتُه تصير نقطةَ استلام الطلب.**
			// انظر `recipient_location.go`.
			r.Post("/my/location-requests", s.handleCustomerRequestLocation)
			r.Get("/my/location-requests/{id}", s.handleCustomerLocationRequest)
			// **ويشارك موقعَه المباشرَ مع الكابتن** (قرارُ المالك ٢٠٢٦-١٠-١٦) — آخرُ نقطةٍ وحدَها،
			// **ويوقفها متى شاء.** انظر `live_location.go`.
			r.Post("/orders/{id}/live-location", s.handleCustomerLiveLocation)
			r.Delete("/orders/{id}/live-location", s.handleStopCustomerLiveLocation)
			r.Put("/orders/{id}/elsewhere", s.handleCustomerElsewhere)
			// **والطرفُ الآخر بالأمانة وتوصيلة المتجر يشارك موقعَه من تطبيقه** (قرارُ المالك ٢٠٢٦-١١-٢٨) —
			// برقم حسابه، وبعد «نعم» وحدَها. انظر `party_live.go`.
			r.Get("/my/party-orders", s.handlePartyOrders)
			r.Get("/my/party-orders/{id}", s.handlePartyOrder)
			r.Post("/my/party-orders/{id}/answer", s.handlePartyAnswer)
			r.Post("/my/party-orders/{id}/live-location", s.handlePartyLiveLocation)
			r.Delete("/my/party-orders/{id}/live-location", s.handleStopPartyLiveLocation)
			r.Post("/my/party-orders/{id}/pay-fee", s.handlePartyPayFee)
			// **أثرُ كود الخصم قبل الطلب** — والقواعدُ نفسُها لا نسخةٌ منها.
			r.Post("/promo/preview", s.handlePromoPreview)
			r.Post("/orders/{id}/rating", s.handleRateOrder)
			// إلغاء الزبون — كان حقّاً في خارطة الحالات بلا باب يوصله
			r.Post("/orders/{id}/cancel", s.handleCustomerCancelOrder)

			// ── حديثُ الطلب — بابٌ واحدٌ لطرفيه ──────────────────────
			//
			// **وهو هنا لا في مجموعة السائق ولا مجموعة الزبون**: المسارُ
			// واحدٌ يناديه الاثنان، **والخادمُ يعرف أيَّهما من جلسته.**
			//
			// **ومساران متطابقان يفترقان**: يُصلَح شرطٌ في أحدهما ويُنسى
			// الآخر، **فيقرأ السائقُ ما لا يقرؤه الزبونُ من الحديث نفسِه.**
			//
			// **ولا دورَ يُشترَط هنا** — `Permit` تردّ ٤٠٤ لمن ليس طرفاً،
			// **وحارسُ الدور يمنع سائقاً أن يقرأ حديثَ طلبه** لو وُضع.
			// **وإنذاراتي — يراها صاحبُها أيَّ دورٍ كان.**
			r.Get("/my/warnings", s.handleMyWarnings)
			// **وسجلُّ المحادثات** — المفتوحةُ والمنتهية، حجّةً عند الخلاف.
			r.Get("/my/chats", s.handleMyChats)
			r.Get("/orders/{id}/messages", s.handleOrderMessages)
			r.Post("/orders/{id}/messages", s.handleSendOrderMessage)
			// **وصورةٌ أو رسالةٌ صوتيّة** (قرارُ المالك ٢٠٢٦-١١-١٢) — الصلاحيةُ نفسُها.
			r.Post("/orders/{id}/messages/attachment", s.handleSendOrderAttachment)
			r.Get("/my/orders", s.handleMyOrders)
			r.Get("/my/orders/{id}", s.handleMyOrder)
			// **مسحُ السجلّ من عند الزبون** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — `customer_hide_handlers.go`.
			r.Post("/my/orders/{id}/hide", s.handleHideMyOrder)
			r.Post("/my/orders/hide-finished", s.handleHideMyFinishedOrders)
			r.Get("/my/wallet", s.handleMyWallet)
			// **شحن المحفظة بشام كاش** (قرار المالك ٢٠٢٦-١١-٢٥، `shamcash_topup_handlers.go`).
			r.Get("/my/shamcash", s.handleMyShamcash)
			r.Post("/my/shamcash/receipt", s.handleMyShamcashReceipt)
			r.Post("/my/shamcash/topups", s.idempotent(s.handleCreateShamcashTopup))
			// **أله توصيلةٌ مجانيّةٌ الآن؟** (قرارُ المالك ٢٠٢٦-١٠-٢٦) — لتقول الشاشةُ «مجانيّة» قبل الطلب.
			r.Get("/my/free-delivery", s.handleMyFreeDelivery)
			// **بطاقة رحّال غو وكرت اليوم** (قرارُ المالك ٢٠٢٦-١١-٢٧) — loyalty_handlers.go
			r.Get("/my/stamp-card", s.handleMyStampCard)
			// **«جوائز رحّال غو»** (قرارُ المالك ٢٠٢٦-١١-٢٣) — حالي وأصنافُ المتجر والرابحون.
			r.Get("/prizes/me", s.handlePrizesMe)
			r.Get("/prizes/items", s.handlePrizeItems)
			// **ومسابقةُ النقاط** (قرارُ المالك ٢٠٢٦-١١-٢٥): حضورٌ يوميّ ومتابعةُ الصفحتين.
			// **ولا بابَ للزبون يردّ أسماءَ غيره أو نقاطَهم** — الترتيبُ الكاملُ للّوحة وحدَها.
			r.Post("/prizes/checkin", s.handlePrizeCheckIn)
			r.Post("/prizes/follow", s.handlePrizeFollow)
			// **«سلّتك ناطرتك»** (قرارُ المالك ٢٠٢٦-١١-٢٥) — العميلُ يُبلغ حالَ سلّته ويُفرغها.
			r.Put("/my/cart-state", s.handleCartState)
			r.Delete("/my/cart-state", s.handleCartStateClear)
			// **بابُ الشكوى عند الطلب لا في رقم هاتف.**
			//
			// كانت التذاكرُ تُفتح من لوحة الإدارة وحدَها: يتّصل الزبونُ فيفتح
			// موظّفٌ تذكرةً بالنيابة عنه. **فمن لم يجد من يردّ لم يجد باباً** —
			// وشكواه تضيع ونحن لا نعلم أنّها وقعت. **والصمتُ يُقرأ رضاً وهو
			// ليس رضاً.**
			r.Get("/my/orders/{id}/complaint-reasons", s.handleComplaintReasons)
			r.Get("/my/orders/{id}/complaint", s.handleMyComplaint)
			r.Post("/my/orders/{id}/complaint", s.handleOpenComplaint)
			// عناوينه المحفوظة — يكتبها مرّة ويستعملها دائماً
			r.Get("/my/addresses", s.handleMyAddresses)
			r.Post("/my/addresses", s.handleCreateAddress)
			// **والتعديلُ باب** — (قرارُ المالك ٢٠٢٦-٠٨-١٨: «يمكن
			// تعديلها أو حذفها»). **ومن أخطأ في طابقه كان يحذف
			// وينشئ** فيفقد كونَه الافتراضيَّ ويعيد التقاطَ نقطته.
			r.Patch("/my/addresses/{id}", s.handleUpdateAddress)
			r.Delete("/my/addresses/{id}", s.handleDeleteAddress)
			r.Post("/my/addresses/{id}/default", s.handleSetDefaultAddress)
			// المفضّلة — زرٌّ واحد ينقلب، فنقطةٌ واحدة تقلبه
			r.Get("/my/favorites", s.handleMyFavorites)
			r.Post("/my/favorites/{id}", s.handleToggleFavorite)
			// بيانات التوب بار الموحّدة لأي مستخدم (اسم، صورة، رصيد) وإدارة صورته
			r.Get("/me/summary", s.handleMeSummary)
			r.Patch("/me/name", s.notStaff(s.handleSetMyName))
			r.Post("/me/avatar", s.notStaff(s.handleMyAvatar))
			r.Delete("/me/avatar", s.notStaff(s.handleDeleteMyAvatar))
			// صورةُ قائمة الطلب الخاصّ (٢٠٢٦-١١-١١) — تُرفع قبل الطلب ويُرسل معرّفُها معه.
			r.Post("/me/custom-photo", s.notStaff(s.handleMyCustomPhoto))
			r.Get("/my/ratings", s.handleMyRatings)
			// **شكاواه هو** — والتذاكرُ كلُّها كانت تحت /admin، فلا يرى صاحبُها حالَها
			r.Get("/my/tickets", s.handleMyTickets)
			// **وتفصيلُها بردودها، وردُّه عليها ما دامت مفتوحة** — PRQ-2
			// (`CUST-SUP-013`/`014`): كان الردُّ تحت `/admin` وحدَه، **فلا
			// يرى الزبونُ جوابَ المنصّة ولا يردّ.** والعزلُ في المعالج.
			r.Get("/my/tickets/{id}", s.handleMyTicketDetail)
			r.Post("/my/tickets/{id}/replies", s.handleMyTicketReply)
			r.Get("/me/reputation", s.handleMeReputation)
			r.Get("/me/notifications", s.handleMyNotifications)
			// **وإلغاءُ «أخبرني» بحسابٍ** — **ولا يُحبَس أحدٌ في
			// تسويقٍ دائم.**
			r.Post("/me/demand/cancel", s.handleDemandCancel)
			// **أجهزةُ الدفع — لكلّ دورٍ لا للسائق وحدَه.**
			//
			// **الزبونُ ينتظر «طلبُك في الطريق»، والمتجرُ ينتظر طلباً**،
			// **والسائقُ ينتظر عرضاً.** وثلاثتُهم يغلقون الشاشة.
			// ══════════════════════════════════════════════════════
			// **وفحصُ الإشعارات — يقول لماذا لا يرنّ**
			// ══════════════════════════════════════════════════════
			//
			// (وقع ٢٠٢٦-٠٨-١٤: جُرّب على جهازٍ حقيقيٍّ فلم يرنّ،
			//  **والجهازُ مسجَّلٌ والمفتاحُ مضبوطٌ والمشروعُ متطابق** —
			//  ولم يكن في المنصّة ما يقول أين وقفت الرسالة.)
			//
			// **ولكلّ حسابٍ على نفسه** — لا للإدارة وحدَها: **السائقُ
			// الذي لا تصله إشعاراتٌ يفحص بنفسه** ويقول للمكتب ما ردّ.
			r.Post("/me/devices/test", s.handlePushTest)
			r.Post("/me/devices", s.handleDeviceRegister)
			r.Delete("/me/devices", s.handleDeviceUnregister)
			// **واشتراكُ المتصفّح** — الزبونُ والمتجرُ على الويب (٢٠٢٦-١٠-١٧).
			r.Post("/me/webpush", s.handleWebPushSubscribe)
			r.Delete("/me/webpush", s.handleWebPushUnsubscribe)
			// العنونة: مساعدة لتحديد المواقع — لأي مستخدم مسجّل
			r.Get("/geo/reverse", s.handleGeoReverse)
			r.Get("/geo/search", s.handleGeoSearch)
			r.Post("/me/notifications/read", s.handleMarkNotificationRead)
			// طلبات سحب الرصيد — لأي صاحب رصيد (مندوب اليوم، سائق مع تطبيقه)
			r.Get("/me/payouts", s.handleMyPayouts)
			r.Post("/me/payouts", s.idempotent(s.handleCreatePayout))
		})

		// لوحة المندوب — دور المبيعات حصراً (قراءة: كوده ومتاجره وعمولاته)
		r.Route("/rep", func(r chi.Router) {
			r.Use(s.RequireAuth)
			r.Use(s.RequireRoles("sales"))
			// **وما يكتبه المندوبُ في أصناف متجره وعروضه يُسمَع عند الزبون** (٢٠٢٦-١٠-٠٦) — كان يُبلَّغ
			// المكتبُ وحدَه، **فيبقى السوقُ عند الزبون قديماً حتّى يُعاد فتحُه.**
			r.Use(s.announceWrites)
			r.Get("/me", s.handleRepMe)
			r.Get("/merchants", s.handleRepMerchants)
			// تفاصيل عميل: طلباته وعمولة المندوب عن كلٍّ منها — شفافية العمولة
			r.Get("/merchants/{id}", s.handleRepMerchantDetail)
			// **«أضف فرع» لعميله** (قرارُ المالك ٢٠٢٦-١١-١٠) — `branch_requests.go`.
			r.Get("/merchants/{id}/branch-requests", s.handleRepBranchList)
			r.Post("/merchants/{id}/branch-requests", s.handleRepBranchCreate)
			r.Get("/wallet", s.handleRepWallet)
			r.Get("/leads", s.handleRepLeads)
			// يسجّل عميلاً باسمه من الميدان — يبقى معلّقاً حتى موافقة الإدارة
			r.Post("/leads", s.idempotent(s.handleRepCreateLead))
			// **«بحاجة معلومات» يصلحها المندوب ويعيدها «جديداً»** (قرارُ المالك ٢٠٢٦-١٠-٢٧)
			r.Put("/leads/{id}", s.handleRepResubmitLead)
			r.Get("/categories", s.handleRepCategories) // تصنيفات المتاجر للنموذج — الفعّالةُ وحدَها
			// **وهدفُ المندوب كهدف السائق** — المقياسُ يختلف والمعنى واحد.
			r.Get("/incentives", s.handleMyIncentives)

			// ══════════════════════════════════════════════════════════
			// **وقائمةُ عميله يبنيها نيابةً عنه**
			// ══════════════════════════════════════════════════════════
			//
			// (طلبُ المالك ٢٠٢٦-٠٨-١٨: «نفس الفورم الموجود عند مدير
			//  المنصّة والموجود عند المتجر موجودٌ عند المندوب».)
			//
			// **ومتجرٌ ينضمّ ولا يفتح لوحتَه** — صاحبُه في متجره لا في
			// حاسوب، **وسوقٌ فيه متاجرُ بلا أصنافٍ سوقٌ فارغ.**
			//
			// **والمعالجاتُ هي معالجاتُ الإدارة نفسُها** — **ونسخةٌ
			// ثالثةٌ من المنطق تعني ثلاثةَ أماكنَ يُصلَح فيها العيبُ
			// ويُنسى ثالثُها.** ولا يُزاد إلّا حارسٌ يسأل: **أهذا
			// المتجرُ عميلُه؟**
			r.Group(func(r chi.Router) {
				r.Use(s.repMenuGuard)
				r.Get("/stores/{id}/menu", s.handleRepMenu)
				r.Get("/stores/{id}/sections", s.handleRepStoreSections)
				// **وأقسامُ السوق التي يظهر فيها متجرُ عميله** (قرارُ المالك ٢٠٢٦-١١-٠٤) — الباب نفسُه
				// عند المتجر، **والحارسُ يحصره بالمندوب الحاليّ لمتجره.**
				r.Put("/stores/{id}/sections", s.handleRepSetStoreSections)
				r.Get("/stores/{id}/hours", s.handleRepGetHours)
				r.Put("/stores/{id}/hours", s.handleRepSetHours)
				// **ولا يكتب المندوبُ سعرَ الصرف** (قرارُ المالك ٢٠٢٦-١٠-١٢: «المندوب ما يغيّره
				// أبداً، يجي من صفحة المتجر وللقراءة فقط عنده») — يقرؤه من تفصيل متجره.
				// ══════════════════════════════════════════════════
				// **ولا أبوابَ لأقسام المتجر هنا**
				// ══════════════════════════════════════════════════
				//
				// **فُتحت ٢٠٢٦-٠٨-١٨ ثمّ تبيّن أنّ الأقسامَ لا تُنشأ**:
				// `GetMenu` تردّ أقسامَ السوق التي فيها أصناف، **ولا
				// تقرأ جدولَ أقسام المتجر أصلاً.** (قرارُ المالك
				// ٢٠٢٦-٠٨-٠٧: «الأدمنُ هو من يزرع الأقسام».)
				//
				// **فما نادَتها شاشةٌ قطّ** — **وبابٌ مفتوحٌ بلا حاجةٍ
				// سطحُ هجومٍ بلا مقابل**، ويُقرأ غداً على أنّه ميزةٌ
				// قائمةٌ فيُبنى عليه.
				// **وعروضُ عميله كقائمته** — **الحارسُ نفسُه**
				// (`repClient`: `merchants.sales_rep_user_id`).
				//
				// **ولا يُخترَع للمندوب سلطانٌ جديد** — **وهي
				// العلاقةُ القائمةُ التي يكتب بها في قائمته.**
				r.Get("/stores/{id}/offers", s.handleRepOffers)
				r.Post("/stores/{id}/offers", s.idempotent(s.handleRepCreateOffer))
				r.Post("/stores/{id}/offers/{offerID}/stop", s.handleRepStopOffer)
				r.Post("/stores/{id}/menu/items", s.idempotent(s.handleRepCreateItem))
				r.Patch("/menu/items/{itemID}", s.handleRepUpdateItem)
				r.Delete("/menu/items/{itemID}", s.handleRepDeleteItem)
				// **وقائمةُ المشروبات كما عند المتجر** (طلبُ المالك ٢٠٢٦-١٠-١٩).
				r.Get("/stores/{id}/drinks", s.handleRepGetDrinks)
				r.Put("/stores/{id}/drinks", s.handleRepSetDrinks)
				// **خياراتُ الصنف الجاهزة ونسخُ صنفٍ والأسعارُ دفعةً واحدة** (٢٠٢٦-١٠-٢٧).
				r.Get("/stores/{id}/option-presets", s.handleRepOptionPresets)
				r.Put("/stores/{id}/option-presets", s.handleRepSetOptionPresets)
				r.Post("/stores/{id}/menu/prices", s.handleRepBulkPrice)
				r.Post("/menu/items/{itemID}/duplicate", s.handleRepDuplicateItem)
				// **وشعارُ متجر عميله** (طلبُ المالك ٢٠٢٦-١٠-١٩).
				r.Put("/stores/{id}/logo", s.handleRepSetLogo)
				// **ونسبةُ عمولة متجر عميله** (قرارُ المالك ٢٠٢٦-١١-٠٤: «بين ال0 وال10 بالمية») —
				// فوراً بلا موافقة المكتب، وبحدَّين من الإعدادات، وكلُّ تبديلٍ مقيَّدٌ بقيمتيه.
				r.Patch("/stores/{id}/commission", s.handleRepSetCommission)
			})
			// ══════════════════════════════════════════════════════════
			// **ورفعُ الصورة خارجَ الحارس — ولا بدّ**
			// ══════════════════════════════════════════════════════════
			//
			// **كان داخلَه فردّ ٤٠٣ في كلّ مرّة** (قِيس على الجهاز
			// ٢٠٢٦-٠٨-١٨: المندوبُ يختار صورةً فتقول له الشاشةُ «هذا
			// الحسابُ ليس حساب سائق»).
			//
			// **والحارسُ يسأل عن معرّفٍ في المسار** — `id` أو `itemID`
			// أو `sectionID` — **وهذا البابُ لا معرّفَ فيه**، فيقع في
			// «الافتراضُ منعٌ» فيُردّ.
			//
			// **ولا متجرَ يُحرَس هنا أصلاً**: الرفعُ يُنشئ صفَّ وسيطٍ لا
			// يخصّ أحداً، **والربطُ يقع في نداءِ الصنف** — وذاك محروس.
			// **ودورُ `sales` يكفيه** كما يكفي رفعَ صورة الحساب.
			r.Post("/media", s.handleUploadMedia)
			// **وأقسامُ السوق يقرؤها كما يقرؤها المتجر** — **وبلاها يبني
			// المندوبُ أصنافاً لا تظهر في التصفّح** حتّى يصنّفها الأدمن.
			// **ولا حارسَ لها**: قائمةٌ عامّةٌ لا تخصّ متجراً.
			r.Get("/platform-sections", s.handleMerchantPlatformSections)
		})

		// بوابة السائق — كان الطرف الوحيد بلا باب رغم أن الخارطة تخوّله سبعة انتقالات
		r.Route("/driver", func(r chi.Router) {
			r.Use(s.RequireAuth)
			r.Use(s.RequireRoles("driver"))
			r.Get("/me", s.handleDriverMe)
			r.Post("/shift", s.handleDriverShift)
			// **طلبُ سكّر الدوام قبل نهاية دوام المنصّة** (قرارُ المالك ٢٠٢٦-١٢-٠١).
			r.Get("/shift/close-request", s.handleDriverShiftCloseRequestGet)
			r.Post("/shift/close-request", s.handleDriverShiftCloseRequest)
			r.Delete("/shift/close-request", s.handleDriverShiftCloseRequestCancel)
			// **عدّادُ الدرّاجة — صورةٌ ورقم عند فتح الدوام وسكّره** (قرارُ المالك ٢٠٢٦-١١-٠٥،
			// `driver_odometer.go`): تُرفع قبل `/shift` ويُرسل معرّفُها معه.
			r.Post("/odometer", s.handleDriverOdometer)
			// **شروطُ العمل وموافقتُه عليها** (قرارُ المالك ٢٠٢٦-١١-٠٥) — `driver_terms.go`.
			r.Get("/terms", s.handleDriverTerms)
			r.Post("/terms/accept", s.handleDriverTermsAccept)
			// **أفضل أوقات الشغل** — أكثرُ ثلاثِ ساعاتٍ طلباً في آخر ١٤ يوماً، أرقامٌ مجمَّعةٌ (`driver_busy_hours.go`).
			r.Get("/busy-hours", s.handleDriverBusyHours)
			// **موضعُه — يُرسله هو ولا يُخمَّن.** ومنه تُقاس المسافةُ إلى
			// المتجر، **والترتيبُ بالدور عدلٌ في الوقت أعمى في المكان.**
			r.Post("/location", s.handleDriverLocation)
			// **ودفعةٌ لِما جُمع بلا شبكة** — انظر `driver_location_batch.go`.
			// **والمفردةُ تبقى للمتصفّح**: نبضةٌ في ثانيتها لا تحتاج طابوراً.
			r.Post("/location/batch", s.handleDriverLocationBatch)
			r.Get("/queue", s.handleDriverQueue)
			// **أسبابُ التعذّر من الخادم** — قائمةٌ تُكرَّر في مكانين تفترق
			// حين يُضاف سببٌ في أحدهما (driver_return.go)
			r.Get("/fail-reasons", s.handleFailReasons)
			// **الطارئ** — ضغطةٌ واحدة: موقعٌ يُلتقط، وعملياتٌ تُنبَّه، وطلبٌ
			// يُحرَّر. **ومن كُسرت يدُه لا يملأ ثلاث شاشات.**
			r.Post("/orders/{id}/emergency", s.handleDriverEmergency)
			// **إثباتُ التسليم** — صورةٌ وإحداثياتٌ ووقت. والمعيارُ العالميّ
			// ثلاثةٌ لا واحد. (انظر `delivery_proof.go`)
			//
			// **ولا بابَ تخطٍّ للسائق** (قرارُ المالك ٢٠٢٦-٠٩-٢٧): التخطّي إذنُ
			// عملياتٍ مُخوَّلٌ (`/admin/orders/{id}/proof-exception`)، لا كلمةُ سائق.
			r.Post("/orders/{id}/proof", s.handleDeliveryProof)
			// **إرجاعُ البضاعة** — لمتاجرِ الاسترداد وحدها
			r.Post("/orders/{id}/return", s.handleDriverReturn)
			// **و«سلّمت البضاعة» — نهايةُ مشوار الإرجاع** (قرارُ المالك ٢٠٢٦-١٠-٠٣،
			// `driver_goods_handed.go`): وقتٌ وموضعٌ تراهما الإدارة.
			r.Post("/orders/{id}/goods-handed", s.handleDriverGoodsHanded)
			// **وتوثيقُ ما اتُّفق عليه في الطلب الخاصّ** — بعد المحادثة.
			r.Post("/orders/{id}/agree", s.handleAgreeCustom)
			// **وبعد الاستلام يطلب تعديل ثمن البضاعة والزبون يوافق** (قرار المالك ٢٠٢٦-١١-٠٦).
			r.Post("/orders/{id}/price-request", s.handleDriverPriceRequest)
			// **وبالطلب العادي «طلب تعديل»: ناقص · الزبون لغاه · انزاد صنف — والمكتب يوافق**
			// (قرارُ المالك ٢٠٢٦-١١-١٠). انظر `order_edit_request.go`.
			r.Post("/orders/{id}/edit-request", s.idempotent(s.handleDriverEditRequest))
			r.Get("/orders/{id}/edit-request", s.handleDriverGetEditRequest)
			r.Post("/orders/{id}/edit-request/withdraw", s.handleDriverWithdrawEditRequest)
			// **«اطلب تعديل الأجرة» لطلب الواتساب** (قرارُ المالك ٢٠٢٦-١١-١٨) — والإدارة توافق.
			// **«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — الطلبُ للإدارة، و«رجع طلب واحد» فوراً. `order_split.go`.
			r.Post("/orders/{id}/split", s.handleDriverSplitRequest)
			// **قبضُ المستحقّات: يومي/أسبوعي/شهري** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — `captain_payout.go`.
			r.Get("/payout-cycle", s.handleDriverPayoutCycle)
			r.Put("/payout-cycle", s.handleDriverSetPayoutCycle)
			r.Delete("/orders/{id}/split", s.handleDriverSplitUndo)
			r.Post("/orders/{id}/fee-request", s.handleDriverFeeRequest)
			r.Get("/orders/{id}/fee-request", s.handleDriverGetFeeRequest)
			r.Get("/orders", s.handleDriverOrders)
			// **مسارُ الطرف الحاليّ** — خطُّ الشوارع ومسافتُه ومدّتُه.
			// **ونداءٌ وحدَه لا حقلٌ في القائمة**: القائمةُ خمسةُ طلبات
			// تُقرأ كلَّ ثوان، **والمسارُ يلزم لواحدٍ في يده.**
			r.Get("/orders/{id}/route", s.handleDriverOrderRoute)
			// **وارتباطُ الأثر بالمسار** — المرحلة ٨ب.
			//
			// **ولا يُنادى في حلقة** (البند ٢٠ من التحليل): عند
			// اشتباهٍ مستمرّ لا مع كلّ قراءة.
			r.Post("/orders/{id}/road-correlation", s.handleRoadCorrelation)
			// **سجلُّه** — ما نفّذه نجح أم فشل. **وما انتهى كان يختفي**، فلا
			// يجد طلباً يتذكّره ليُبلّغ عنه. (انظر `driver_history.go`)
			r.Get("/orders/history", s.handleDriverHistory)
			r.Get("/orders/report-reasons", s.handleDriverReportReasons)
			// **وما آل إليه طلبٌ خرج من يده** — لماذا اختفى (`driver_outcome.go`).
			r.Get("/orders/{id}/outcome", s.handleDriverOrderOutcome)
			// **وبلاغُ المرحلة من البابِ نفسِه بحقل `code`** — «لدي مشكلة» لا
			// تُغلق الطلب (قرارُ المالك ٢٠٢٦-١٠-٠٢، `driver_stage_report.go`).
			r.Post("/orders/{id}/report", s.handleDriverReportOrStage)
			// **ومن وقف عند بابه يقيّمه** — الزبونُ يرى الطعامَ ولا يرى
			// المطبخ. (`merchant_rating_handlers.go`)
			r.Post("/orders/{id}/rate-merchant", s.handleDriverRateMerchant)
			r.Post("/orders/{id}/accept", s.handleDriverAccept)
			// **والرفضُ ينقل الدورَ فوراً** — بدل انتظار انقضاء المهلة.
			r.Post("/orders/{id}/decline", s.handleDriverDecline)
			r.Post("/orders/{id}/transition", s.handleDriverTransition)
			// **«إحضار»: ما دفعه بمكان الاستلام** — والمتجرُ يوافق (قرارُ المالك ٢٠٢٦-١٠-١٦).
			r.Post("/orders/{id}/fetch-amount", s.handleDriverFetchAmount)
			r.Post("/orders/{id}/release", s.handleDriverRelease)
			// **«اطلب موقع الزبون المباشر»** (قرارُ المالك ٢٠٢٦-١٠-٢١، live_request.go).
			r.Post("/orders/{id}/request-live-location", s.handleDriverRequestLiveLocation)
			// **ما يضيفه السائقُ للخريطة** (قرارات المالك ٢٠٢٦-١٠-٢١، map_contrib_handlers.go).
			r.Post("/orders/{id}/entrance", s.handleDriverEntrance)
			r.Post("/road-closures", s.handleDriverRoadClosure)
			r.Post("/landmarks", s.handleDriverLandmark)
			// **ومعالمُه اليوم من المطلوب** (قرارُ المالك ٢٠٢٦-١١-٠٥، landmark_quota.go).
			r.Get("/landmarks/today", s.handleDriverLandmarksToday)
			r.Get("/cash", s.handleDriverCash)
			// **وما إله عالمكتب من طلباتٍ دُفعت من المحفظة** (٢٠٢٦-١١-٢٠، order_debts.go).
			r.Get("/order-debts", s.handleDriverOrderDebts)
			// **هدفُه وما ناله** — ومكافأةٌ لا يراها صاحبُها لم تُصرف في نظره.
			r.Get("/incentives", s.handleMyIncentives)
		})

		// بوابة المتجر — صاحب المتجر حصراً، وكل نقطة تتحقق من الملكية
		r.Route("/merchant", func(r chi.Router) {
			r.Use(s.RequireAuth)
			r.Use(s.RequireRoles("merchant"))
			// **وما يكتبه صاحبُ المتجر يُسمَع في جيب الزبون** — انظر
			// `announceWrites`.
			r.Use(s.announceWrites)
			// **وصورةُ الصنف تُرفع من بوّابته** — كان الرفعُ للإدارة وحدَها،
			// **فصاحبُ المطعم لا يملك أن يضع صورةً لصنفه.** (طلبُ المالك
			// ٢٠٢٦-٠٨-٠٧.) والأنواعُ محصورةٌ في `merchantKinds`.
			r.Post("/media", s.handleMerchantUploadMedia)
			r.Get("/stores", s.handleMerchantStores)
			// **«أضف فرع»** (قرارُ المالك ٢٠٢٦-١١-١٠) — `branch_requests.go`.
			r.Get("/branch-requests", s.handleMerchantBranchList)
			r.Post("/stores/{id}/branch-requests", s.handleMerchantBranchCreate)
			// **ومن أُنذر يرى إنذارَه.** إشعارٌ يمرّ في الشريط يُقرأ مرّةً
			// ويُنسى، **ثمّ يُحظر المتجرُ ولم يعلم أنّ عليه شيئاً.**
			r.Get("/warnings", s.handleMerchantWarnings)
			r.Get("/stores/{id}/orders", s.handleMerchantOrders)
			r.Get("/stores/{id}/menu", s.handleMerchantMenu)
			r.Get("/stores/{id}/menu/no-photo", s.handleMerchantNoPhotoItems)
			// **Paged menu** (owner 2026-11-07: «ما يصير يكون بطيء») — a light summary, then small
			// keyset pages filtered on the server. The full /menu above stays for old app versions.
			r.Get("/stores/{id}/menu/summary", s.handleMerchantMenuSummary)
			r.Get("/stores/{id}/menu/items", s.handleMerchantMenuItems)
			r.Get("/stores/{id}/reports", s.handleMerchantReports)
			r.Get("/stores/{id}/top-items", s.handleMerchantTopItems)
			r.Post("/stores/{id}/emergency", s.handleMerchantEmergency)
			r.Get("/orders/{id}", s.handleMerchantGetOrder)
			r.Post("/orders/{id}/transition", s.handleMerchantTransition)
			// **وبابُ القسم الصريح** — طلبٌ بعدّة محطّات، لمالكٍ له فيه فرعان (`merchant_parts.go`).
			r.Post("/orders/{id}/parts/{storeID}/transition", s.handleMerchantPartTransition)
			// حلقة المطبخ: الجاهزية علامةٌ يرفعها من يعرف، وساعاته وإعداداته بيده
			r.Post("/orders/{id}/ready", s.handleMerchantReady)
			// ══════════════════════════════════════════════════════════
			// **وبابُ شكوى المتجر** — (قرارُ المالك ٢٠٢٦-٠٨-١٦)
			// ══════════════════════════════════════════════════════════
			//
			// **وكان يُشتكى عليه ولا يشتكي**: يُنذَر ويُحظَر بعدّاد
			// مخالفات، **ولا يُسمع منه.**
			r.Get("/report-reasons", s.handleMerchantReportReasons)
			r.Post("/orders/{id}/report", s.handleMerchantReport)
			// **ومن أبلغ يرى جوابَه** — (طلبُ المالك ٢٠٢٦-٠٨-٢٣.) **وبلاغٌ
			// يمضي بلا شاشةٍ تقول ما صار به يُحسب ضائعاً**، فيُعاد أو
			// يُحلّ في الشارع. انظر `merchant_reports.go`.
			r.Get("/my-reports", s.handleMerchantMyReports)
			// **وما رُفع عليه** — (بلاغُ المالك 2026-08-26: «الشكاوي
			// يلي عليه ويلي اله»). **وشكوى تُعالَج قبل أن تصير
			// إنذاراً خيرٌ للطرفين.**
			r.Get("/stores/{id}/reports-against", s.handleMerchantReportsAgainst)
			r.Get("/stores/{id}/hours", s.handleMerchantGetHours)
			r.Put("/stores/{id}/hours", s.handleMerchantSetHours)
			// **قائمةُ المشروبات — تُكتب مرّةً وتنضاف لكلّ الأصناف** (٢٠٢٦-١٠-١٩).
			r.Get("/stores/{id}/drinks", s.handleMerchantGetDrinks)
			// **رقمُ الطلبات بحسب الدوام، وموظّفو المتجر** (قرارُ المالك ٢٠٢٦-١٠-٢٠) —
			// والموظّفُ لا يدير الموظّفين (`notStaff`).
			r.Get("/stores/{id}/order-phones", s.handleMerchantGetOrderPhones)
			r.Put("/stores/{id}/order-phones", s.handleMerchantPutOrderPhones)
			r.Get("/staff", s.notStaff(s.handleMerchantListStaff))
			r.Post("/staff", s.notStaff(s.handleMerchantAddStaff))
			r.Delete("/staff/{staffID}", s.notStaff(s.handleMerchantRemoveStaff))
			r.Put("/stores/{id}/drinks", s.handleMerchantSetDrinks)
			// **خياراتُ الصنف الجاهزة ونسخُ صنفٍ والأسعارُ دفعةً واحدة** (٢٠٢٦-١٠-٢٧).
			r.Get("/stores/{id}/option-presets", s.handleMerchantOptionPresets)
			r.Put("/stores/{id}/option-presets", s.handleMerchantSetOptionPresets)
			r.Post("/stores/{id}/menu/prices", s.handleMerchantBulkPrice)
			r.Post("/menu/items/{itemID}/duplicate", s.handleMerchantDuplicateItem)
			// **مزامنةُ الأسعار والكميّات من الأمين** (٢٠٢٦-١٠-١٩) — انظر price_sync_handlers.go.
			r.Get("/stores/{id}/price-sync", s.handleMerchantPriceSyncInfo)
			r.Post("/stores/{id}/price-sync/file", s.handleMerchantPriceSyncFile)
			r.Post("/stores/{id}/price-sync/token", s.handleMerchantPriceSyncToken)
			r.Post("/stores/{id}/price-sync/request", s.handleMerchantPriceSyncRequest)
			r.Put("/stores/{id}/price-sync/interval", s.handleMerchantPriceSyncInterval)
			r.Get("/stores/{id}/price-sync/agent", s.handleMerchantPriceSyncAgentDownload)
			r.Post("/stores/{id}/price-sync/stop", s.handleMerchantPriceSyncStop)
			r.Post("/stores/{id}/price-sync/pause", s.handleMerchantPriceSyncPause)
			r.Post("/stores/{id}/price-sync/resume", s.handleMerchantPriceSyncResume)
			r.Post("/stores/{id}/price-sync/delete-imported", s.handleMerchantPriceSyncDeleteImported)
			// **كلّ صنف من الأمين يروح على قسمو** (٢٠٢٦-١١-٠٧) — انظر price_sync_groups_handlers.go.
			r.Get("/stores/{id}/price-sync/groups", s.handleMerchantPriceSyncGroups)
			r.Put("/stores/{id}/price-sync/groups", s.handleMerchantPriceSyncSetGroups)
			r.Post("/stores/{id}/price-sync/auto-sort", s.handleMerchantPriceSyncAutoSort)
			r.Get("/stores/{id}/price-sync/pending", s.handleMerchantPriceSyncPending)
			r.Post("/stores/{id}/price-sync/move", s.handleMerchantPriceSyncMove)
			// **«حطّ الباقي بقسم منوّعات»** (٢٠٢٦-١١-٠٧).
			r.Post("/stores/{id}/price-sync/move-rest", s.handleMerchantPriceSyncMoveRest)

			// ══════════════════════════════════════════════════════════
			// **أقسامُ المتجر — ما يبيعه هو لا ما تبيعه المنصّة**
			// ══════════════════════════════════════════════════════════
			//
			// (بلاغُ المالك 2026-08-26: «مو معقول كل الأقسام تطلع عند
			//  كل المتاجر… مطعم شو علاقته بالأحذية؟»)
			//
			// **و`platform-sections` تبقى كما هي** — تُقرأ في شاشة
			// الاختيار نفسِها، **ومن قصرها على ما اختير لم يستطع أن
			// يزيد.**
			r.Get("/stores/{id}/sections", s.handleMerchantStoreSections)
			r.Put("/stores/{id}/sections", s.handleMerchantSetStoreSections)
			r.Patch("/stores/{id}/settings", s.handleMerchantSettings)
			// **وطريقةُ مستحقّاته يبدّلها بنفسه** — للطلبات الجديدة وحدَها.
			r.Patch("/stores/{id}/settlement-method", s.handleMerchantOwnSettlementMethod)
			r.Patch("/menu/items/{itemID}/availability", s.handleMerchantItemAvailability)
			// القائمة بضاعته: يضيف ويعدّل ويحذف بنفسه — الحارس مختلف والعملية واحدة
			r.Post("/stores/{id}/menu/sections", s.handleMerchantCreateSection)
			// **والقسمُ يُعدَّل** — كان يُنشأ ويُحذف لا غير، فمن أخطأ حرفاً في
			// اسمه لم يملك تصحيحَه، **وأصنافُه تمنع حذفَه.** (٢٠٢٦-٠٨-٠٧.)
			r.Patch("/menu/sections/{sectionID}", s.handleMerchantUpdateSection)
			r.Delete("/menu/sections/{sectionID}", s.handleMerchantDeleteSection)
			// أقسامُ السوق ليختار الصنفُ موضعَه — **والمراجعةُ تبقى الحارس.**
			r.Get("/platform-sections", s.handleMerchantPlatformSections)
			// ══════════════════════════════════════════════════════════
			// **وعروضُ متجره يبنيها بنفسه** (`OF`، ٢٠٢٦-٠٩-١٥)
			// ══════════════════════════════════════════════════════════
			//
			// **وكانت عند الإدارة وحدَها** — **فصاحبُ المطعم يتّصل
			// ليُنزَل له خصمٌ على صنفٍ اليومَ وحدَه.**
			//
			// **والحارسُ حارسُ قائمته نفسُه** (`ownsMerchant`) —
			// **ولم تُوسَّع قدرتُه إلى قدرة المحتوى**: **بابٌ آخرُ
			// يسأل سؤالاً أضيق.**
			r.Get("/stores/{id}/offers", s.handleMerchantOffers)
			r.Post("/stores/{id}/offers", s.idempotent(s.handleMerchantCreateOffer))
			r.Post("/stores/{id}/offers/{offerID}/stop", s.handleMerchantStopOffer)
			r.Post("/stores/{id}/menu/items", s.idempotent(s.handleMerchantCreateItem))
			// **«لدي توصيلة»** (الخطوة ١٨) — المتجرُ يطلب سائقاً لغرضٍ جاهزٍ عنده.
			// **والإنشاءُ بمفتاح منع التكرار** — لا توصيلتان ولا خصمان.
			r.Get("/stores/{id}/delivery-quote", s.handleMerchantDeliveryQuote)
			// **بطاقتا المتجر** (٢٠٢٦-١١-٢٧) — loyalty_handlers.go
			r.Get("/stores/{id}/stamp-card", s.handleMerchantStampCard)
			r.Get("/stores/{id}/deliveries", s.handleMerchantDeliveries)
			r.Post("/stores/{id}/deliveries", s.idempotent(s.handleMerchantCreateDelivery))
			// **مستلموه السابقون يُقترحون وقتَ الكتابة** (قرارُ المالك ٢٠٢٦-١١-٠٥) —
			// merchant_recipients_handlers.go
			r.Get("/stores/{id}/delivery-recipients", s.handleMerchantDeliveryRecipients)
			r.Delete("/stores/{id}/delivery-recipients/{phone}", s.handleMerchantHideDeliveryRecipient)
			// **ورابطُ موقع المستلِم يُقرأ نقطة** (٢٠٢٦-١٠-٠٨) — merchant_location_link.go
			r.Post("/stores/{id}/resolve-location", s.handleMerchantResolveLocation)
			// **«اطلب الموقع من المستلم»** (٢٠٢٦-١٠-٢٩) — رسالةُ واتساب برابطٍ، recipient_location.go
			r.Post("/stores/{id}/location-requests", s.handleMerchantRequestLocation)
			r.Get("/location-requests/{id}", s.handleMerchantLocationRequest)
			// **وسعرُ صرفه** — الأصنافُ الدولاريّةُ تُحسب منه (٢٠٢٦-١٠-١٢، `exchange_rate_handlers.go`).
			r.Patch("/stores/{id}/exchange-rate", s.handleMerchantExchangeRate)
			r.Get("/deliveries/{id}", s.handleMerchantDelivery)
			r.Post("/deliveries/{id}/cancel", s.handleMerchantCancelDelivery)
			// **«إحضار»: موافقةُ المتجر على مبلغ السائق** (قرارُ المالك ٢٠٢٦-١٠-١٦) — fetch_amount_handlers.go
			r.Post("/deliveries/{id}/fetch-amount/approve", s.handleMerchantApproveFetchAmount)
			r.Post("/deliveries/{id}/fetch-amount/reject", s.handleMerchantRejectFetchAmount)
			r.Patch("/menu/items/{itemID}", s.handleMerchantUpdateItem)
			r.Delete("/menu/items/{itemID}", s.handleMerchantDeleteItem)
		})

		// نقاط الإدارة — أدمن/عمليات فقط، والتعديلات الحساسة للأدمن حصراً
		r.Route("/admin", func(r chi.Router) {
			r.Use(s.RequireAuth)
			// المالية عضو في مكتب المنصة: كانت المجموعة تسمح للأدمن والعمليات فقط،
			// فتُحجب المالية عند الباب — وتصير المسارات المعلَّمة "أدمن/مالية"
			// (المحفظة، تسوية الصندوق، حلّ التذاكر، صرف السحوبات) غير قابلة للوصول
			// لمن أُنشئت له. الحراسة الدقيقة تبقى على كل مسار حسّاس بذاته.
			// **وبابُ السطح الإداريّ بقدرةٍ لا بأسماءِ أدوار** —
			// `ADG-1`. **والقديمةُ تمرّ لأنّها مبذورةٌ بقدراتها.**
			r.Use(s.RequireAnyCapability)
			// **وسياسةُ كلّ مسارٍ من جدولٍ مركزيّ** — `ADG-2`.
			r.Use(s.enforceAdminPolicy)
			// **وثالثُ الشروط**: **إثباتُ تأكيدٍ لهذا الفعل بعينه**
			// — `ADG-3`. **وترتيبُ الوسائط هو ترتيبُ الشروط.**
			r.Use(s.requireStepUp)
			// **ورابعُها تشكيلُ الحمولة** — `XG-42`: **البابُ ليس
			// الحمولة**، **ومن بلغ المسارَ لا ينال كلَّ حقولِه.**
			// **وبعد التخويل لأنّ القدراتِ تُقرأ من سياقه.**
			r.Use(s.shapeResponse)
			// **وما تكتبه اللوحةُ يُسمَع في الجيب** — انظر `announceWrites`.
			r.Use(s.announceWrites)
			// **وبابُ الإصدار داخلَ السطح الإداريّ** — **فلا يبلغه
			// من لا جلسةَ له**، ولا من لا قدرةَ له بالفعل المُؤكَّد.
			r.Post("/step-up", s.handleStepUp)
			r.Get("/whatsapp", func(w http.ResponseWriter, _ *http.Request) {
				httpx.JSON(w, http.StatusOK, s.otpStatus())
			})

			// ══════════════════════════════════════════════════════
			// **وصحّةُ المنصّة الداخليّة** — دورةُ ٧٠أ
			// ══════════════════════════════════════════════════════
			//
			// **وتحت السطح الإداريّ لا بجانبه**: **فيرث أربعةَ حرّاسٍ
			// قائمين** — جلسةٌ، وقدرةٌ ما، وسياسةُ الجدول
			// (`observability.read`)، وتشكيلُ الردّ. **ومن بنى له
			// حراسةً ثانيةً بجانب القائمة بنى معجمَ صلاحيّاتٍ
			// ثانياً ينحرف.**
			r.Get("/ops/health", s.handleOpsHealth)
			// **وشاشةُ المراقب لمن يرى الطلبات، وحالُ الخادم لكلّ موظّف**
			// (قرارُ المالك ٢٠٢٦-١٠-٠٤ — «مراقبة التشغيل»، البندان ٢ و٣).
			r.Get("/ops/monitor", s.handleOpsMonitor)
			r.Get("/ops/status", s.handleOpsStatus)
			// **وأخطاءُ الخادم مجمَّعةً** — بقدرة الرصد (مراقبةُ المنصّة ٢٠٢٦-١٠-٠٩).
			r.Get("/monitoring/errors", s.handleMonitoringErrors)
			// **وزرُّ «تلقائي/يدوي» لشاشتي الطلبات والانضمام** — `auto_mode.go`.
			r.Get("/auto-mode/orders", s.handleGetAutoMode("orders"))
			r.Put("/auto-mode/orders", s.handleSetAutoMode("orders"))
			r.Get("/auto-mode/leads", s.handleGetAutoMode("leads"))
			r.Put("/auto-mode/leads", s.handleSetAutoMode("leads"))

			// ══════════════════════════════════════════════════════
			// **خريطةُ العمليات**
			// ══════════════════════════════════════════════════════
			//
			// **وصلاحيّاتٌ مسمّاةٌ لا أدوارٌ خشنة** (البند ٣٢):
			// **`AQ-1` فجوةٌ قائمة**، ولا يُبنى نظامُ صلاحيّاتٍ كامل
			// هنا — **لكنّ الأسماءَ تُكتب من اليومَ في موضعٍ واحد**
			// (`opsmap.Perm`)، فحين يُبنى تُبدَّل خريطةُ الترجمة
			// **ولا يُفتَّش عن `roles` في عشرين معالجاً.**
			r.Route("/ops-map", func(r chi.Router) {
				// **وبابُ السطح الإداريّ بقدرةٍ لا بأسماءِ أدوار** —
				// `ADG-1`. **والقديمةُ تمرّ لأنّها مبذورةٌ بقدراتها.**
				r.Use(s.RequireAnyCapability)
				r.Get("/meta", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapMeta))
				r.Get("/drivers", s.requirePerm(opsmap.PermViewDrivers, s.handleOpsMapDrivers))
				r.Get("/merchants", s.requirePerm(opsmap.PermViewMerchants, s.handleOpsMapMerchants))
				r.Get("/orders", s.requirePerm(opsmap.PermViewOrders, s.handleOpsMapOrders))
				// **المداخلُ المحفوظة ونقاطُ الوقوف المتعلَّمة** (٢٠٢٦-١٢-٠٢) — طبقتان للخريطة، لمن يرى الطلبات.
				r.Get("/doors", s.requirePerm(opsmap.PermViewOrders, s.handleOpsDoors))

				// **الشريطُ والزبائنُ والمكتب** (قرارُ المالك ٢٠٢٦-١٠-٠٥) —
				// **والزبائنُ خلايا مجمَّعةٌ لا بيوت**، والمكتبُ اسمٌ ودورٌ لمن حضر.
				r.Get("/summary", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapSummary))
				r.Get("/customers", s.requirePerm(opsmap.PermViewOrders, s.handleOpsMapCustomers))
				r.Get("/office", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapOffice))

				// **بلاغاتُ السائقين للخريطة** (قرارات المالك ٢٠٢٦-١٠-٢١) — الطرقُ المسكَّرة
				// والمعالمُ المقترحة: تُقرأ لمن يفتح الخريطة، وتُقرَّر لمن يملك التغطية.
				r.Get("/road-closures", s.requirePerm(opsmap.PermViewMap, s.handleAdminRoadClosures))
				r.Delete("/road-closures/{id}", s.requirePerm(opsmap.PermManageCoverage, s.handleAdminClearRoadClosure))
				r.Get("/landmark-suggestions", s.requirePerm(opsmap.PermViewMap, s.handleAdminLandmarkSuggestions))
				r.Post("/landmark-suggestions/{id}/decide", s.requirePerm(opsmap.PermManageCoverage, s.handleAdminDecideLandmark))
				// **ومعالمُ السائقين بيومها وشارتُها** (قرارُ المالك ٢٠٢٦-١١-٠٥، landmark_admin.go).
				r.Get("/landmark-suggestions/count", s.requirePerm(opsmap.PermViewMap, s.handleAdminLandmarkCount))
				r.Get("/landmarks/daily", s.requirePerm(opsmap.PermViewMap, s.handleAdminLandmarksDaily))

				// **الخريطةُ من حركة السائقين** (قرارُ المالك ٢٠٢٦-١١-٠٣) — كثافةٌ وشوارعُ مقترحة.
				r.Get("/street-candidates", s.requirePerm(opsmap.PermViewMap, s.handleStreetCandidates))
				r.Get("/street-candidates/summary", s.requirePerm(opsmap.PermViewMap, s.handleMapLearningSummary))
				r.Get("/street-candidates/heat", s.requirePerm(opsmap.PermViewMap, s.handleMapLearningHeat))
				r.Get("/street-candidates/export", s.requirePerm(opsmap.PermManageCoverage, s.handleStreetCandidatesExport))
				r.Post("/street-candidates/run", s.requirePerm(opsmap.PermManageCoverage, s.handleMapLearningRun))
				r.Post("/street-candidates/{id}/decide", s.requirePerm(opsmap.PermManageCoverage, s.handleStreetCandidateDecide))

				// **تعلّم الطرق: اتّجاه واحد وسرعة حقيقية** (قرارُ المالك ٢٠٢٦-١١-٠٣).
				r.Get("/oneway-candidates", s.requirePerm(opsmap.PermViewMap, s.handleOnewayCandidates))
				r.Get("/oneway-candidates/export", s.requirePerm(opsmap.PermManageCoverage, s.handleOnewayExport))
				r.Post("/oneway-candidates/{id}/decide", s.requirePerm(opsmap.PermManageCoverage, s.handleOnewayDecide))
				r.Get("/road-speeds", s.requirePerm(opsmap.PermViewMap, s.handleRoadSpeeds))
				r.Get("/road-speeds/summary", s.requirePerm(opsmap.PermViewMap, s.handleRoadSpeedsSummary))
				r.Get("/road-learning/summary", s.requirePerm(opsmap.PermViewMap, s.handleRoadLearningSummary))
				r.Post("/road-learning/run", s.requirePerm(opsmap.PermManageCoverage, s.handleRoadLearningRun))

				// **أماكنُ بلا اسمٍ وأسامي** (قرارُ المالك ٢٠٢٦-١١-٠٣) — مرشَّحو معالمَ من وقفات السائقين وعناوين الزبائن.
				r.Get("/place-candidates", s.requirePerm(opsmap.PermViewMap, s.handlePlaceCandidates))
				r.Post("/place-candidates/run", s.requirePerm(opsmap.PermManageCoverage, s.handlePlaceCandidatesRun))
				r.Post("/place-candidates/{id}/decide", s.requirePerm(opsmap.PermManageCoverage, s.handlePlaceCandidateDecide))
				// **والمُقَرُّ من أسماء الأحياء والشوارع** يُصدَّر لدفعة بناء البلاطات التالية.
				r.Get("/area-names/export", s.requirePerm(opsmap.PermManageCoverage, s.handleAreaNamesExport))

				// **والتغطيةُ تُقرأ لمن يفتح الخريطة، وتُكتب لمن
				// يملكها** — **رسمُ مضلَّعٍ يبدّل من تصله المنصّة.**
				r.Get("/coverage", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapCoverage))
				r.Post("/coverage", s.requirePerm(opsmap.PermManageCoverage, s.handleOpsMapCoverageSave))
				r.Put("/coverage/{id}", s.requirePerm(opsmap.PermManageCoverage, s.handleOpsMapCoverageSave))
				// **أجرةُ المنطقة** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — بقدرة إدارة التغطية. `order_split.go`.
				r.Post("/coverage/{id}/fee", s.requirePerm(opsmap.PermManageCoverage, s.handleZoneFee))
				r.Post("/coverage/{id}/active",
					s.requirePerm(opsmap.PermManageCoverage, s.handleOpsMapCoverageActive))

				// **وكثافةُ الطلب بالمكان الإداريّ** — «كم في دمشق؟».
				r.Get("/coverage-demand/places", s.handleDemandByPlace)
				r.Get("/coverage-requests",
					s.requirePerm(opsmap.PermViewDemand, s.handleOpsMapRequests))
				r.Patch("/coverage-requests/{id}",
					s.requirePerm(opsmap.PermManageCoverage, s.handleOpsMapRequestUpdate))

				// **«طلباتُ التوسّع» قسمٌ مستقلّ** (قرارُ المالك ٢٠٢٦-١٠-٠٤) —
				// **والإبلاغُ بزرٍّ يدويٍّ لمن يملك التغطية.**
				r.Get("/expansion", s.requirePerm(opsmap.PermViewDemand, s.handleExpansion))
				r.Get("/expansion/reminder",
					s.requirePerm(opsmap.PermViewDemand, s.handleExpansionReminder))
				r.Post("/expansion/notify",
					s.requirePerm(opsmap.PermManageCoverage, s.handleExpansionNotify))

				// **والفروعُ تُقرأ لمن يفتح الخريطة، وتُكتب لمن
				// يملكها** — **وافتتاحُ فرعٍ قرارُ عملٍ لا تشغيلٌ يوميّ.**
				r.Get("/branches", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapBranches))
				r.Post("/branches", s.requirePerm(opsmap.PermManageBranches, s.handleOpsMapBranchSave))
				r.Put("/branches/{id}", s.requirePerm(opsmap.PermManageBranches, s.handleOpsMapBranchSave))
				r.Get("/areas", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapAreas))
				r.Post("/areas", s.requirePerm(opsmap.PermManageBranches, s.handleOpsMapAreaSave))
				r.Put("/areas/{id}", s.requirePerm(opsmap.PermManageBranches, s.handleOpsMapAreaSave))

				// **ونشاطُ المندوبين ملاحظةٌ لا حَدّ** (البند ٢٤):
				// **لا مسارَ هنا يردّ تسجيلاً ولا تحويلَ متجرٍ بسبب
				// موضعٍ جغرافيّ.**
				r.Get("/reps", s.requirePerm(opsmap.PermViewRepActivity, s.handleOpsMapReps))

				// **والتحليلاتُ لقطةٌ لا بثّ** (البند ٤٤) — ولا تُرسَل
				// خريطةُ كثافةٍ كاملةٌ في كلّ ثانية.
				r.Get("/demand", s.requirePerm(opsmap.PermViewDemand, s.handleOpsMapDemand))
				r.Get("/opportunities",
					s.requirePerm(opsmap.PermViewDemand, s.handleOpsMapOpportunities))

				// **والبحثُ يُقَصُّ بصلاحيّات الباحث** — **ومن وجد اسمَ
				// من لا يملك رؤيتَه عرف أنّه موجود.**
				r.Get("/search", s.requirePerm(opsmap.PermViewMap, s.handleOpsMapSearch))
			})
			// **وفكُّ الاقتران بابُ إعادة الربط** — (قرارُ المالك ٢٠٢٦-٠٨-١٠:
			// «إذا تمّ فصلُ الاقتران لا يوجد زرٌّ لإعادة ربط الجهاز»).
			//
			// **والرمزُ لا يُولَّد إلّا لجهازٍ بلا هويّة** — فمن أراد ربطاً
			// جديداً يفكّ القديمَ أوّلاً. **وللأدمن وحدَه**: فكُّه يوقف كلَّ
			// رموز التحقّق حتّى يُمسح رمزٌ جديد.
			r.Post("/whatsapp/unpair", func(w http.ResponseWriter, r *http.Request) {
				if s.otpUnpair == nil {
					s.respondErr(w, httpx.ErrNotFound)
					return
				}
				if err := s.otpUnpair(r.Context()); err != nil {
					s.respondErr(w, err)
					return
				}
				s.audit(r, "admin.whatsapp_unpair", "platform", "", map[string]any{})
				httpx.JSON(w, http.StatusOK, map[string]any{"unpaired": true})
			})
			// ══════════════════════════════════════════════════════════
			// **وطلبُ الرمز صريحٌ — ولا يُولَّد وحدَه**
			// ══════════════════════════════════════════════════════════
			//
			// (قرارُ المالك ٢٠٢٦-٠٨-١٠: «الكودُ لا يجب أن يظهر تلقائيّاً —
			//  يظهر حين أطلبه بزرّ ربطِ جهاز، هيك الأصول».)
			//
			// **ورمزٌ يُولَّد بلا طلبٍ ينتهي بلا مسح** — فيُسجَّل «انتهت
			// المهلة» كلَّ دقيقتين، **ويقرؤه صاحبُ المنصّة عطباً دائماً.**
			//
			// **وهو بابٌ يُفتح لا مجرّدَ زرّ**: من مسح رمزاً معروضاً على
			// شاشةٍ منسيّةٍ ربط هاتفَه هو ببوت المنصّة.
			r.Post("/whatsapp/pair", func(w http.ResponseWriter, r *http.Request) {
				if s.otpPair == nil {
					s.respondErr(w, httpx.ErrNotFound)
					return
				}
				s.otpPair()
				s.audit(r, "admin.whatsapp_pair", "platform", "", map[string]any{})
				httpx.JSON(w, http.StatusOK, map[string]any{"pairing": true})
			})

			r.Post("/media", s.handleUploadMedia)
			r.Get("/users", s.handleAdminListUsers)
			r.Get("/users/stats", s.handleAdminUserRoleCounts)
			r.Get("/users/export", s.handleAdminUsersExport)
			r.Get("/users/{id}", s.handleAdminGetUser)
			r.Get("/users/{id}/activity", s.handleAdminUserActivity)
			r.Get("/users/{id}/feedback", s.handleAdminUserFeedback)
			r.Get("/users/{id}/financials", s.handleAdminUserFinancials)
			// **وإنذاراتُ الحساب — لأيّ دورٍ كان.**
			//
			// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «اجعله لكلّ الأدوار حتّى الزبون».)
			r.Get("/users/{id}/warnings", s.handleAdminUserWarnings)
			r.Get("/users/{id}/warn-reasons", s.handleWarnReasons)
			r.Get("/categories", s.handleListCategories)
			// **أقسامُ المنصة** — ما نبيعه، لا من نشتري منه.
			r.Get("/sections", s.handleListPlatformSections)
			// **وأصنافُ القسم كما هي** — لا كما يراها الزبون: من يفتح قسماً
			// ليقرّر إطفاءَه يريد ما فيه كلَّه، **بما لا يظهر ولماذا.**
			r.Get("/sections/{id}/items", s.handleSectionItems)
			// ══════════════════════════════════════════════════════════
			// **«السوق» — أصنافُ كلّ المتاجر** (قرارُ المالك ٢٠٢٦-١٠-٠٤)
			// ══════════════════════════════════════════════════════════
			//
			// **والأحدثُ أوّلاً بعلامة «جديد»** — وعدّادُ القائمة الجانبيّة
			// يُقرأ من `new-count` ويُصفَّر بـ`seen` حين يُفتح السوق.
			r.Get("/market/items", s.handleMarketItems)
			r.Post("/market/items/bulk", s.handleMarketItemsBulk)
			r.Get("/market/new-count", s.handleMarketNewCount)
			r.Post("/market/seen", s.handleMarketSeen)
			r.Get("/market/stores", s.handleMarketStores)
			r.Get("/market/quality", s.handleMarketQuality)
			// **وحذفُ البيانات التجريبيّة بقائمةٍ صريحةٍ أكّدها الموظّف** —
			// لا حذفَ آليّاً ولا بنمطٍ يُرسَل.
			r.Post("/market/test-data/delete", s.handleMarketTestDataDelete)
			// **وصورُ السوق من بابها** بقائمةٍ بيضاء (قرارُ المالك ٢٠٢٦-١٠-٠٥).
			r.Post("/market/media", s.handleMarketUploadMedia)
			// **وصنفُ السوق من بابه** (قرارُ المالك ٢٠٢٦-١٠-٠٥) — المعالِجُ نفسُه
			// الذي يخدم ملفَّ المتجر، **بقدرة السوق لا بقدرة إدارة المتاجر.**
			r.Post("/market/stores/{id}/items", s.handleCreateItem)
			r.Patch("/market/items/{itemID}", s.handleUpdateItem)
			r.Get("/merchants", s.handleListMerchants)
			// **ومتجرٌ بعينه لملفّه** — كان يُبحث عنه بالاسم في القائمة،
			// **ومتجران متشابها الاسم يُخلطان.**
			r.Get("/merchants/{id}", s.handleAdminGetMerchant)
			r.Get("/merchants/{id}/menu", s.handleGetMenu)
			// **ومشروباتُ المتجر للإدارة** (قرارُ المالك ٢٠٢٦-١٠-٢٦) — المنطقُ نفسُه الذي للمتجر والمندوب.
			r.Get("/merchants/{id}/drinks", s.handleAdminGetDrinks)
			r.Get("/merchants/{id}/hours", s.handleGetHours)
			r.Get("/merchants/{id}/warnings", s.handleAdminMerchantWarnings)
			r.Get("/zones", s.handleListZones)
			r.Get("/promos", s.handleListPromos)
			// **«التوصيل المجاني»** — عرضٌ بفترة (قرارُ المالك ٢٠٢٦-١٠-٢٣).
			r.Get("/free-delivery", s.handleGetFreeDelivery)
			// **ملخّصُ العروض وموافقاتُها وجدولُ الدعوات** (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/promos/summary", s.handlePromoSummary)
			r.Get("/promo-approvals", s.handleListPromoApprovals)
			r.Post("/promo-approvals/{id}/approve", s.handleDecidePromoApproval(true))
			r.Post("/promo-approvals/{id}/reject", s.handleDecidePromoApproval(false))
			r.Get("/referrals", s.handleAdminReferrals)
			r.Get("/prizes/leaderboard", s.handleAdminPrizeLeaderboard)
			r.Get("/prizes/draws", s.handleAdminPrizeDraws)
			r.Get("/prizes/store", s.handleAdminPrizeStore)
			r.Get("/banners", s.handleListBanners)
			r.Get("/settings", s.handleListSettings)
			// **مثالٌ ماليٌّ حيٌّ بجانب مفاتيح المال** — يحسبه المحرّكُ لا الشاشة (٢٠٢٦-١٠-٠٤).
			r.Get("/settings/money-example", s.handleSettingsMoneyExample)
			// **وحالُ التطبيق تُقرأ مع لوح الإعدادات** — قراءةٌ لا تبديل.
			r.Get("/launch", s.handleLaunchState)
			r.Get("/stats", s.handleAdminStats)
			// **رئيسيّةُ مدير المنصّة** — `platform.overview` (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/overview", s.handleAdminOverview)
			// **زوّارُ الموقع والتحميلات** (طلبُ المالك ٢٠٢٦-١٠-٠٧).
			r.Get("/site-stats", s.handleSiteStats)
			r.Get("/reports", s.handleReports)
			// سجلّ الأحداث — لكلّ من ملك `audit.read`، **والمبالغُ تُحذف في
			// الخادم عمّن لا يملك قراءةَ المال** (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/audit", s.handleAdminAudit)
			r.Get("/audit/actors", s.handleAdminAuditActors)
			// **والتصديرُ يُكتب في السجلّ نفسِه قبل أن يُسلَّم.**
			r.Get("/audit/export", s.handleAdminAuditExport)
			// حاملو الخزينة المحتملون — للأدمن وحده (merchant_violations.go)
			r.Get("/treasury-candidates", s.handleTreasuryCandidates)
			// **والمدنُ تُدار من اللوحة لا بهجرة** — من أراد دمشقَ غداً
			// يكتبها. (انظر `city_handlers.go`.)
			r.Get("/cities", s.handleAdminCities)
			r.Post("/cities", s.handleCreateCity)
			r.Put("/cities/{id}", s.handleUpdateCity)
			r.Delete("/cities/{id}", s.handleDeleteCity)
			// ══════════════════════════════════════════════════════
			// **وتقسيمُ سوريا يُدار من اللوحة كذلك**
			// ══════════════════════════════════════════════════════
			//
			// (قرارُ المالك ٢٠٢٦-٠٨-٣٠.) **والقراءةُ لكلّ موظّفٍ في
			// اللوحة، والكتابةُ للأدمن وحدَه** — كما في المدن حرفاً:
			// **تقسيمُ الدولة ليس ما يُبدّله من يتابع طلباً.**
			r.Get("/governorates", s.handleAdminGovernorates)
			r.Get("/districts", s.handleAdminDistricts)
			r.Post("/governorates", s.handleCreateGovernorate)
			r.Put("/governorates/{id}", s.handleUpdateGovernorate)
			r.Delete("/governorates/{id}", s.handleDeleteGovernorate)
			r.Post("/districts", s.handleCreateDistrict)
			r.Put("/districts/{id}", s.handleUpdateDistrict)
			r.Delete("/districts/{id}", s.handleDeleteDistrict)
			r.Get("/users/{id}/wallet", s.handleAdminWalletStatement)
			// ══════════════════════════════════════════════════
			// **مساراتٌ مُرحَّلةٌ إلى القدرات** — `ADG-1`
			// ══════════════════════════════════════════════════
			//
			// **أربعةٌ تمثيليّةٌ تُثبت العمارة**: إعدادٌ حسّاسٌ ·
			// مالٌ · أدوارٌ · تدخّلٌ تشغيليّ.
			//
			// **والباقي مجرودٌ لـ`ADG-2`** — ولا يُدَّعى إغلاقُ
			// `RBAC-01`.
			r.With(s.RequireCapability(authz.FinanceManage)).
				Post("/users/{id}/wallet", s.idempotent(s.handleAdminWalletApply))
			// **وطلباتُ الحركة اليدويّة تنتظر الماليّة** — (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/wallet-requests", s.handleListWalletRequests)
			r.Post("/wallet-requests/{id}/approve", s.handleDecideWalletRequest(true))
			r.Post("/wallet-requests/{id}/reject", s.handleDecideWalletRequest(false))
			// **وعناوينُه في ملفّه** — من يتابع شكوى «لم يصلني» يحتاج أن يرى
			// أين يسكن قبل أن يسأل.
			// **ورابطٌ موقَّعٌ لوسيطٍ شخصيّ** — `D13`.
			//
			// **والوسائطُ الشخصيّةُ تأتي موقَّعةً في ردودها أصلاً**
			// (إثباتُ التسليم في الطلب · الصورةُ في الملفّ)، **وهذه
			// لمن بيده مسارٌ ويريد رابطاً حيّاً** — تدقيقٌ أو نزاع.
			r.Get("/media/sign", s.handleSignMedia)
			r.Get("/users/{id}/addresses", s.handleAdminUserAddresses)
			// **وأحاديثُه في ملفّه** — (قرارُ المالك ٢٠٢٦-٠٨-١٥): من يحكم
			// في نزاعٍ يعرف اسمَ الإنسان لا رقمَ الطلب.
			r.Get("/users/{id}/chats", s.handleAdminUserChats)

			// الطلبات — غرفة العمليات تدير ولا تُنشئ (قرار 18):
			// الإنشاء حصراً عبر واجهات الزبون (الموقع/التطبيق)
			// **إلّا طلبَ الواتساب** (قرارُ المالك ٢٠٢٦-١١-٠٥): يكتبه الموظّفُ من رسالةٍ وصلته
			// فينزل للسائقين مباشرةً — `/whatsapp-orders` أدناه بقدرته (`orders.whatsapp`).
			r.Get("/orders", s.handleListOrders)
			r.Get("/orders/alerts", s.handleOrderAlerts)
			// **عدّاداتُ لوحة الطلبات وإعداداتُها** — بشرط فلاترها (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/orders/board", s.handleOrdersBoard)
			r.Get("/orders/{id}", s.handleGetOrder)
			// **وحديثُ طرفيه — يُقرأ ولا يُكتب.** (قرارُ المالك ٢٠٢٦-٠٨-١٠:
			// «في حال حصول أيّ تجاوزٍ يمكننا الرجوع إليه».)
			//
			// **ومسارٌ ثانٍ لا توسعةُ صلاحية الطرفين**: لو صارت الإدارةُ طرفاً
			// لَاستطاعت أن تكتب، **فيقرأ الزبونُ سطراً باسم سائقه لم يقله.**
			r.Get("/orders/{id}/chat", s.handleAdminOrderChat)
			// **صورة محجوزة فيها رقم ← «مرّرها»** (٢٠٢٦-١١-٢٠، chat_media_scan.go).
			r.Post("/order-messages/{id}/release", s.handleReleaseHeldChatPhoto)
			// إرسال الطلب إلى المتجر على واتساب — في وضع «المنصة تدير»
			r.Get("/orders/{id}/message", s.handleOrderMessagePreview)
			r.Post("/orders/{id}/whatsapp", s.handleSendOrderToMerchant)
			// **تفصيلُ مال الطلب** — مقروءاً من الدفتر (order_breakdown.go).
			// للمالية والأدمن: يحوي أنصبةَ الأطراف وربحَ المنصة.
			r.Get("/orders/{id}/breakdown", s.handleOrderBreakdown)
			// **وتصحيحُ تسويةٍ قديمة بقيدٍ مقابل** — لا بتصفير البيانات.
			// **والأدمنُ وحدَه**: قيدٌ ماليٌّ يُنشأ بيد.
			r.Post("/orders/{id}/recompute", s.handleRecomputeSettlement)
			// **«ما استلمت العمولة»** — المتجرُ أخذ الثمنَ كاملاً من السائق: تُمحى العمولةُ
			// ويُصحَّح الأطرافُ بقيودٍ جديدة (قرارُ المالك ٢٠٢٦-١٠-٢٦، `commission_waiver_handlers.go`).
			r.Post("/orders/{id}/waive-commission", s.handleWaiveCommission)
			// **وتصحيحُ جواب العمولة عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢).
			r.Post("/orders/{id}/store-commission", s.handleFixStoreCommission)
			r.Get("/merchants/{id}/unpaid-commissions", s.handleMerchantUnpaidCommissions)
			// **تحويلُ الطلب إلى متجرٍ آخر** — قاعدةٌ احتياطية، وسعرُ الزبون
			// لا يُمسّ. (انظر `order_transfer.go`)
			r.Post("/orders/{id}/transfer", s.handleTransferOrder)
			// **والمتاجرُ المرشّحةُ له مرتّبةً بما تقدّمه من أصنافه** — مع مقابلٍ
			// مقترحٍ لكلّ صنف (قرارُ المالك ٢٠٢٦-١٠-٠٣). انظر `order_transfer_candidates.go`.
			r.Get("/orders/{id}/transfer-candidates", s.handleTransferCandidates)
			// **أفعالُ المكتب على قسم متجرٍ في الطلب بعدّة محطّات** (قرارُ المالك ٢٠٢٦-١١-٠٦) —
			// قبولٌ ورفضٌ وشيلٌ بذنبٍ وتحويل. انظر `admin_parts.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/parts/{storeID}/accept", s.handleAdminPartAccept)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/parts/{storeID}/reject", s.handleAdminPartReject)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/parts/{storeID}/remove", s.handleAdminPartRemove)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/parts/{storeID}/transfer", s.handleAdminPartTransfer)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/transition", s.handleOrderTransition)
			// **«تصحيح: الطلب انلغى»** — تسليمٌ سُجّل خطأً (قرارُ المالك ٢٠٢٦-١٠-٢٨). للأدمن وحدَه
			// والمحرّكُ يحرسه، ومسارُه مستقلٌّ عن الاسترجاع. انظر `orders/undeliver.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/undeliver", s.handleOrderUndeliver)
			// **وعند باب الزبون الإدارةُ تُنهي** — السائقُ يُبلّغ ولا يُغلق
			// (قرارُ المالك مساءَ ٢٠٢٦-١٠-٠٢). انظر `door_resolution.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/door-resolution", s.handleDoorResolution)
			// **تدخّلُ الأدمن على عرضِ الطلب المخصَّص** — صعوداً ونزولاً حتّى
			// التسليم (قرارُ المالك ٢٠٢٦-١٠-١٥)، **موثَّقاً**؛ والزيادةُ بعد الاستلام
			// تنتظر تأكيدَ الزبون.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/custom-quote", s.handleAdminOverrideCustomQuote)
			// **صنفٌ غيرُ متوفّر يحذفه المكتبُ قبل الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
			// ويُعاد حسابُ الطلب. انظر `order_item_unavailable.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/items/{itemID}/unavailable", s.handleItemUnavailable)
			// **تعديلُ الطلب العاديّ لحتّى التسليم** (قرارُ المالك ٢٠٢٦-١١-٠٣) — كمّيّةٌ وحذفٌ
			// وإضافةٌ وسعر، بسببٍ إجباريّ. انظر `order_edit.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Get("/orders/{id}/edit-catalog", s.handleOrderEditCatalog)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/edit", s.handleOrderEdit)
			// **«تعديل الأجرة» على كلّ أنواع الطلب لحتّى التسليم** (قرارُ المالك ٢٠٢٦-١١-١٨) — بقدرة
			// التعديل نفسِها، وبمعاينة. انظر `orders/order_fee_edit.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/delivery-fee", s.handleOrderDeliveryFee)
			// **سعرُ طلب الواتساب من الكارت ومن الكابتن** (قرارُ المالك ٢٠٢٦-١١-١٨) — ثمنُ الطلب يكتبه المكتب،
			// وطلبُ أجرة الكابتن يوافق عليه أو يرفضه. انظر `order_fee_request.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/whatsapp-orders/{id}/goods", s.handleOfficeWhatsAppGoods)
			// **الموقعُ المباشر اليوم** (قرارُ المالك ٢٠٢٦-١١-١٨) — سطرٌ بلوحة الطلبات. انظر `orders/live_nudge.go`.
			r.With(s.RequireCapability(authz.OrdersRead)).
				Get("/orders/live-stats", s.handleLiveStats)
			// **طلباتُ «صاروا طلبين» من الكباتن** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — بقدرة «تعديل الأجرة» نفسِها.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Get("/split-requests", s.handleAdminSplitRequests)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/split-requests/{id}/approve", s.handleAdminSplitDecide(true))
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/split-requests/{id}/reject", s.handleAdminSplitDecide(false))
			// **قبضُ مستحقّات الكباتن** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — المستحقّون و«دفعت» بطريق السحب، و«خلص».
			r.With(s.RequireCapability(authz.FinanceRead)).
				Get("/captain-payouts", s.handleAdminCaptainPayouts)
			r.With(s.RequireCapability(authz.PayoutsDecide)).
				Post("/captain-payouts/{id}/paid", s.idempotent(s.handleAdminCaptainPaid))
			r.With(s.RequireCapability(authz.DriversManage)).
				Post("/captain-payouts/all-daily", s.handleAdminCaptainsAllDaily)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Get("/orders/{id}/fee-request", s.handleAdminGetFeeRequest)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/fee-request/approve", s.handleAdminApproveFeeRequest)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/fee-request/reject", s.handleAdminRejectFeeRequest)
			// **طلب تعديل الكابتن** (قرارُ المالك ٢٠٢٦-١١-١٠) — الموافقة من باب التعديل نفسه وبقدرته
			// بعد الاستلام. انظر `order_edit_request.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Get("/orders/{id}/edit-request", s.handleAdminGetEditRequest)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/edit-request/approve", s.handleAdminApproveEditRequest)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/edit-request/reject", s.handleAdminRejectEditRequest)
			// **مشترياتٌ من متجرٍ تابعٍ إلنا** (قرارُ المالك ٢٠٢٦-١٠-١٥) — يُربط قبل توثيق الثمن
			// ويُفكّ، والإرسالُ له بالبابين القائمين. انظر `order_partner.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/partner", s.handleLinkPartner)
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Delete("/orders/{id}/partner", s.handleUnlinkPartner)
			// **«من متجر غير تابع لنا»** (قرارُ المالك ٢٠٢٦-١٠-٢٩) — طلبٌ عاديٌّ نقديٌّ يُقلب
			// مشترياتٍ ويمشي في مسارها القائم. انظر `orders/external_store.go`.
			r.With(s.RequireCapability(authz.OrdersIntervene)).
				Post("/orders/{id}/external-store", s.handleOrderExternalStore)
			// **«طلبات الواتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — الموظّفُ يكتب طلباً وصله على الواتساب
			// فينزل للسائقين مباشرةً بلا موافقة. والقدرةُ في الجدول. انظر `whatsapp_order_handlers.go`.
			r.Get("/whatsapp-orders", s.handleListWhatsAppOrders)
			r.Post("/whatsapp-orders", s.idempotent(s.handleCreateWhatsAppOrder))
			r.Get("/whatsapp-orders/stores", s.handleWhatsAppStores)
			r.Get("/whatsapp-orders/quote", s.handleWhatsAppQuote)
			// **زبونٌ بالرقم** (قرارُ المالك ٢٠٢٦-١١-٢٨) — `wa_customer_lookup.go`.
			r.Get("/whatsapp-orders/lookup", s.handleWhatsAppLookup)
			r.Post("/whatsapp-orders/resolve-location", s.handleWhatsAppResolveLocation)
			r.Post("/whatsapp-orders/{id}/cancel", s.handleCancelWhatsAppOrder)
			// **و«اطلب الموقع» وتصحيحُ العنوان** (ملحقُ المالك ٢٠٢٦-١١-٠٥، أ ود).
			r.Post("/whatsapp-orders/{id}/address", s.handleWhatsAppOrderAddress)
			// **«تعديل الطلب» من الكرت مباشرةً** (طلبُ المالك ٢٠٢٦-١١-٢٤).
			r.Patch("/whatsapp-orders/{id}", s.handleWhatsAppOrderEdit)
			r.Post("/whatsapp-orders/location-requests", s.handleWhatsAppRequestLocation)
			r.Get("/whatsapp-orders/location-requests/{id}", s.handleWhatsAppLocationRequest)
			// **قائمة بوت الواتساب** (قرارُ المالك ٢٠٢٦-١١-٢٧) — طلبُ البوت المعلّق يُوافَق عليه بأجرةٍ أو
			// يُرفض، وطلباتُ التسجيل ككابتن. والقدرةُ في الجدول. انظر `wa_bot_handlers.go`.
			r.Post("/whatsapp-orders/{id}/approve", s.handleApproveWABotOrder)
			r.Post("/whatsapp-orders/{id}/reject", s.handleRejectWABotOrder)
			r.Get("/captain-applications", s.handleListCaptainApplications)
			r.Get("/captain-applications/count", s.handleCountCaptainApplications)
			r.Post("/captain-applications/{id}/status", s.handleCaptainApplicationStatus)

			// ══════════════════════════════════════════════════
			// **وإدارةُ الأدوار بقدرتها لا بكونه `admin`** — `ADG-1`
			// ══════════════════════════════════════════════════
			//
			// **وكانت داخلَ مجموعة `RequireRoles("admin")`** —
			// **فدورٌ يُنشئه الأدمنُ ويمنحه `roles.manage` كان
			// يُردّ**، ويصير المنحُ من اللوحة بلا أثر.
			//
			// **وهي أشدُّ ما في المنصّة خطراً** — **فلا يُصعّد أحدٌ
			// نفسَه**: من لا يملك القدرةَ لا يمنحها لغيره ولا لنفسه.
			r.With(s.RequireCapability(authz.RolesManage)).
				Post("/users/{id}/roles", s.handleAdminGrantRole)
			r.With(s.RequireCapability(authz.RolesManage)).
				Delete("/users/{id}/roles/{role}", s.handleAdminRevokeRole)

			// ══════════════════════════════════════════════════
			// **وإدارةُ الأدوار والقدرات من اللوحة** — `ADG-2`
			// ══════════════════════════════════════════════════
			//
			// **والمعجمُ يُقرأ ولا يُحرَّر**: قدرةٌ جديدةٌ تحتاج
			// مهندساً، **والأدمنُ يُسنِد الموجودَ.**
			r.Get("/roles", s.handleListRoles)
			// **وإنشاءُ الدور — الفعلُ الذي كان ناقصاً** (٧٠ب-و١):
			// **جدولُ السياسة يحجز `/roles` لأيّ فعلٍ منذ `ADG-2`،
			// والمُوجِّهُ لم يسجّل إلّا القراءة.**
			r.Post("/roles", s.handleCreateRole)
			r.Get("/roles/{code}", s.handleRoleDetail)
			// **حذفُ دورٍ خالٍ · مَن يحمله · أثرُ المنح قبل وقوعه**
			// (قرارُ المالك ٢٠٢٦-١٠-٠٤ — قسمُ الأدوار والصلاحيّات).
			r.Delete("/roles/{code}", s.handleDeleteRole)
			r.Get("/roles/{code}/members", s.handleRoleMembers)
			r.Get("/roles/{code}/impact", s.handleRoleImpact)
			r.Get("/capabilities", s.handleListCapabilities)
			r.Post("/roles/{code}/capabilities", s.handleGrantCapability)
			r.Delete("/roles/{code}/capabilities/{cap}", s.handleRevokeCapability)
			r.Post("/orders/{id}/assign", s.handleOrderAssign)
			// **ومرشّحو الإسناد اليدويّ بالقرب** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ١٠).
			r.Get("/orders/{id}/assign-candidates", s.handleAssignCandidates)
			// **و«استلمتها» على الطلب الجديد** — يُسكت الرنين (البند ٥).
			r.Post("/orders/{id}/seen", s.handleOrderSeen)
			// **«أنا عليه» على طلبٍ عالق** — يوقف تكرارَ تذكيره (قرارُ المالك
			// ٢٠٢٦-١٠-٠٤ — «مراقبة التشغيل»، البند ٤).
			r.Post("/orders/{id}/alert-ack", s.handleAlertAck)

			// **ما بعد فشل الطلب** — من يحمل الخسارة (failure_aftermath.go).
			//
			// التعويضُ للمالية والأدمن لا للعمليات: **مالٌ يخرج من المنصة
			// بتقدير إنسان**، وموظّفُ العمليات ليس طرفاً في المال — وهو
			// الفصلُ نفسه المطبَّق على سجلّ الأحداث وحركات المحفظة.
			r.Post("/orders/{id}/compensate-driver", s.handleCompensateDriver)
			// **وطلباتُ التعويض المعلَّقة** — المحرّكُ يكتبها والإنسانُ يقضي فيها
			// (قرارُ المالك ٢٠٢٦-١٠-٠٢). **والموافقةُ هي البابُ أعلاه نفسُه.**
			r.Get("/compensations/pending", s.handlePendingCompensations)
			r.Post("/orders/{id}/compensation/reject", s.handleRejectCompensation)
			// **صفحةُ «التعويضات» الواحدة** (قرارُ المالك ٢٠٢٦-١٠-٠٤) — بمعرّف طلب
			// التعويض لا برقم الطلب (compensations.go).
			r.Get("/compensations", s.handleListCompensations)
			r.Post("/compensations", s.handleProposeCompensation)
			r.Post("/compensations/{id}/approve", s.handleApproveCompensation)
			r.Post("/compensations/{id}/reject", s.handleRejectCompensationByID)
			// **إذنُ استثناءِ إثبات التسليم** — كاميرا معطّلةٌ فيأذن العملياتُ
			// بالتسليم بلا صورة (قرارُ المالك ٢٠٢٦-٠٩-٢٧). **لا يأذن السائقُ
			// لنفسه**: سببٌ إلزاميٌّ ومُدقَّقٌ في المعاملة (delivery_proof.go).
			r.Post("/orders/{id}/proof-exception", s.handleAuthorizeProofException)
			// **المكافآتُ والعقوبات** — مالٌ يخرج بتقدير إنسان،
			// **وموظّفُ العمليات ليس طرفاً في المال**: الحارسُ نفسُه الذي
			// على تعويض السائق.
			// **واليدويُّ طلبٌ يوافق عليه شخصٌ ثانٍ** (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Post("/users/{id}/incentive", s.idempotent(s.handleIncentiveGrant))
			r.Get("/incentive-requests", s.handleListIncentiveRequests)
			r.Post("/incentive-requests/{id}/approve", s.handleDecideIncentiveRequest(true))
			r.Post("/incentive-requests/{id}/reject", s.handleDecideIncentiveRequest(false))
			r.Post("/incentive-alerts/{id}/decide", s.handleDecideIncentiveAlert)
			r.Post("/incentive-failures/{id}/retry", s.handleRetryIncentiveFailure)
			// ومصيرُ البضاعة تحسمه العملياتُ: **هي من يستلمها في المكتب**
			// وتعرف أاستردّها المتجرُ أم رفض. والقيدُ المالي يتبع قرارَها.
			r.Post("/orders/{id}/settle-goods", s.handleSettleGoods) // مهجورة — 410
			r.Post("/orders/{id}/goods", s.handleGoods)
			// **والتعويضُ للماليّة بخطوةٍ ثانية** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ١٢).
			r.Post("/orders/{id}/goods/compensation", s.handleGoodsCompensation)
			r.Post("/orders/{id}/goods/compensation/none", s.handleGoodsNoCompensation)

			// الأقسام التشغيلية لكل دور (قرار 16)
			// **العروضُ والخصومات** — لافتةٌ تُرى وخصمٌ يُطبَّق في الدفتر.
			r.Get("/offers", s.handleAdminOffers)
			r.Get("/offers/audience", s.handleOfferAudience)
			r.Post("/offers", s.handleCreateOffer)
			r.Post("/offers/{id}/active", s.handleSetOfferActive)
			r.Get("/customers", s.handleListCustomers)
			// **الأهدافُ لشهرٍ يُختار** — ومكافأةُ الهدف تنصرف لحالها (`incentives/target.go`).
			r.Get("/incentives/{role}", s.handleIncentiveStandings)
			r.Get("/incentives/{role}/export", s.handleIncentiveExport)
			r.Get("/users/{id}/incentives", s.handleIncentiveList)
			r.Get("/salesreps", s.handleListSalesReps)
			r.Get("/leads", s.handleAdminLeads)
			r.Post("/leads/{id}/status", s.handleAdminLeadStatus)
			// **«أضف فرع»** (قرارُ المالك ٢٠٢٦-١١-١٠) — طابورُ طلبات الفروع، `branch_requests.go`.
			r.Get("/branch-requests", s.handleAdminBranchList)
			r.Get("/branch-requests/count", s.handleAdminBranchCount)
			r.Post("/branch-requests/{id}/approve", s.handleAdminBranchApprove)
			r.Post("/branch-requests/{id}/reject", s.handleAdminBranchReject)

			// طلبات سحب الرصيد: القراءة لمكتب المنصة، والصرف للأدمن والمالية
			r.Get("/payouts", s.handleAdminPayouts)
			r.Post("/payouts/{id}/decide", s.idempotent(s.handleDecidePayout))
			// **الديون** (`financial_obligations`) — تبويبُ «الديون» في الخزينة:
			// الدَّينُ على المتاجر والمناديب، على من وكم ومن أين وكم بقي.
			// **ودفعٌ بالمكتب وشطبٌ — اقتراحٌ يوافق عليه غيرُ مقترِحه** (قراراتُ
			// المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/obligations", s.handleListObligations)
			r.Get("/obligations/export", s.handleExportObligations)
			r.Post("/obligations/{id}/office-cash", s.handleProposeObligationCash)
			r.Post("/obligations/{id}/write-off", s.handleProposeObligationWriteoff)
			r.Get("/obligation-requests", s.handleListObligationRequests)
			r.Post("/obligation-requests/{id}/approve", s.handleDecideObligationRequest(true))
			r.Post("/obligation-requests/{id}/reject", s.handleDecideObligationRequest(false))

			// التذاكر والتعويضات — الحل المالي للأدمن/المالية حصراً
			r.Get("/tickets", s.handleListTickets)
			r.Post("/tickets", s.handleCreateTicket)
			r.Get("/tickets/{id}", s.handleGetTicket)
			r.Post("/tickets/{id}/replies", s.handleTicketReply)
			r.Post("/tickets/{id}/resolve", s.handleTicketResolve)
			// **مكافأةُ بلاغ «طلب رقمي» — كودُ توصيلٍ مجّانيّ** (قرارُ المالك ٢٠٢٦-١١-٠٥).
			r.Post("/tickets/{id}/reward-free-delivery", s.handleTicketRewardFreeDelivery)

			// السائقون والصندوق النقدي
			r.Get("/drivers", s.handleListDrivers)
			// **مراقبةُ حركة السائقين** (قرارُ المالك ٢٠٢٦-١١-٠٣) — `drivers.monitor`.
			r.Get("/driver-monitor", s.handleDriverMonitorList)
			r.Get("/driver-monitor/{id}", s.handleDriverMonitorDay)
			// **وتصحيحُ رقم عدّادٍ غلط فيه السائق** (قرارُ المالك ٢٠٢٦-١١-٠٥) — مُدقَّق، والأصلُ يبقى.
			r.Patch("/driver-odometer/{id}", s.handleAdminOdometerCorrect)
			// **وسماحٌ بفتح الدوام بلا صورةٍ مرّةً واحدة** — بسببٍ مكتوب.
			r.Post("/drivers/{id}/odometer-exemption", s.handleAdminOdometerExemption)
			// **عقوبةُ تأخير فتح الدوام** (قرارُ المالك ٢٠٢٦-١١-١٤) — إجازةُ اليوم وعقوباتُه وإلغاؤها.
			r.Get("/drivers/{id}/late-shift", s.handleAdminDriverLateShift)
			r.Post("/drivers/{id}/leave", s.handleAdminDriverLeave(true))
			r.Delete("/drivers/{id}/leave", s.handleAdminDriverLeave(false))
			r.Post("/late-shift-penalties/{id}/cancel", s.handleCancelLateShiftPenalty)
			r.Get("/driver-monitor/{id}/recent", s.handleDriverMonitorRecent)
			r.Get("/drivers/{id}/cash", s.handleDriverCashStatement)
			// **وكلُّ ما سلّمه — لا النقديُّ وحدَه** (٢٠٢٦-١٠-٣٠) — للعرض فقط.
			r.Get("/drivers/{id}/delivered", s.handleDriverDelivered)
			// **وإغلاقُ دوامٍ نُسي** — من ذهب إلى بيته وعلَمُه مرفوعٌ يبقى في
			// الدور، فيتأخّر كلُّ طلبٍ بمقدار غيابه. **إغلاقٌ فقط لا تشغيل.**
			r.Post("/drivers/{id}/end-shift", s.handleAdminEndShift)
			// **وطلباتُ سكّر الدوام من الكباتن** — الإدارة بتقبل أو بترفض (قرارُ المالك ٢٠٢٦-١٢-٠١).
			r.Get("/shift-close-requests", s.handleAdminShiftCloseRequests)
			r.Post("/shift-close-requests/{id}/approve", s.handleAdminShiftCloseDecide(true))
			r.Post("/shift-close-requests/{id}/reject", s.handleAdminShiftCloseDecide(false))
			// **ما في الشارع مجموعاً** — مالٌ لا يُرى مجموعاً لا يُطالَب به.
			r.Get("/cash/outstanding", s.handleCashOutstanding)
			// **وكشفُ النقد ملفّاً، ومستحقّاتُ المتاجر النقديّة كلُّها** (٢٠٢٦-١٠-٠٤).
			r.Get("/cash/outstanding/export", s.handleCashOutstandingExport)
			r.Get("/cash/merchant-dues", s.handleMerchantCashDues)
			// **مَن يحمل مالاً أصلُه بضاعة** (قرارُ المالك ٢٠٢٦-١١-١٠) — قراءةٌ فقط (`goods_balances.go`).
			r.Get("/finance/goods-balances", s.handleGoodsBalances)
			// **«مصاري الكابتن عالقة»** — قرارُ المكتب (النموذج ٢، القرار ٤).
			r.Post("/orders/{id}/stuck-goods", s.handleStuckGoodsDecision)
			// **«ديون الطلبات»** — الزبونُ دفع الطلبَ كلَّه من المحفظة والكابتنُ إله عالمكتب (٢٠٢٦-١١-٢٠).
			r.Get("/finance/order-debts", s.handleOrderDebtsSummary)
			r.Get("/finance/order-debts/{driverID}", s.handleOrderDebtsOf)
			r.Post("/finance/order-debts/{driverID}/pay", s.handlePayOrderDebts)
			// **نزاعاتُ المنصة مع الأربعة** — المتجرِ والسائقِ والمندوبِ
			// والزبون. **ونزاعٌ لا يُرى مجموعاً لا يُتابَع**، وثلاثةٌ منها لم
			// يكن لها مكانٌ إطلاقاً قبل هجرة `0063`.
			// **إعلانُ المنصة** — أن تخاطب أهلَها بلا واقعةٍ تُولّده.
			// **والأدمنُ وحدَه**: صوتُ المنصة لا يُعار.
			// **وتصديرُ الأصل لا المجاميع** — من شكّ في مجموعٍ عاد إلى السطور.
			// وللمالية والأدمن: فيه أنصبةُ الأطراف وربحُ المنصة.
			r.Get("/orders/export", s.handleOrdersExport)
			r.Get("/ledger/export", s.handleLedgerExport)
			// **التقييماتُ مجموعةً** — «أيُّ سائقٍ يشكو منه الناس؟» سؤالٌ لا
			// جوابَ له إلّا بفتح عشرين ملفّاً، **فلا يُفتح فلا يُعرف.**
			r.Get("/ratings", s.handleAdminRatings)
			// **كلُّ تقييمٍ بسطره** (المالك ٢٠٢٦-١٠-٢٥).
			r.Get("/ratings/list", s.handleAdminRatingsList)
			// ══════════════════════════════════════════════════════════
			// **ومركزُ الإشعارات** (`NT`، ٢٠٢٦-٠٩-١٥)
			// ══════════════════════════════════════════════════════════
			//
			// **والإعلانُ القديمُ باقٍ كما هو** — **يُرسل في الحال
			// بلا صفٍّ ولا جدولة**، **وما زال له من يستعمله.**
			// **وهذه تزيد عليه: مسوّدةٌ وموعدٌ وإلغاءٌ وأثرٌ يُقرأ.**
			r.Get("/campaigns", s.handleCampaignList)
			r.Get("/campaigns/preview", s.handleCampaignPreview)
			r.Post("/campaigns", s.handleCampaignCreate)
			r.Post("/campaigns/{id}/send", s.handleCampaignSend)
			r.Post("/campaigns/{id}/cancel", s.handleCampaignCancel)
			r.Get("/broadcast/count", s.handleBroadcastCount)
			r.Post("/broadcast", s.handleBroadcast)
			// **رسالةٌ للمتاجر** (قرارُ المالك ٢٠٢٦-١١-١٨) — واتساب بفاصلٍ يحمي رقمَ البوت + إشعارُ التطبيق.
			r.Get("/store-message", s.handleStoreMessageState)
			r.Get("/store-message/stores", s.handleStoreMessageStores)
			r.Put("/store-message/config", s.handleStoreMessageConfig)
			r.Post("/store-message/send", s.handleStoreMessageSend)
			r.Post("/store-message/test", s.handleStoreMessageTest)

			// **وملفُّ التطبيق قرارُ هويّةٍ لا قرارُ مال** — للإدارة وحدَها.
			r.Post("/app-file", s.handleUploadAppFile)
			r.Delete("/app-file", s.handleDeleteAppFile)
			r.Get("/disputes", s.handleListDisputes)
			r.Get("/disputes/parties", s.handleDisputeParties)
			// **ومحميٌّ من الضغطتين** — مفتاحُ عدمِ التكرار من الشاشة (المشكلة ١٤).
			r.Post("/disputes", s.idempotent(s.handleCreateDispute))
			// **والحسمُ اقتراحٌ وموافقةُ غيرِ المقترِح** (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Post("/disputes/{id}/propose", s.handleProposeDisputeResolution)
			r.Get("/dispute-resolutions", s.handleListDisputeResolutions)
			r.Post("/dispute-resolutions/{id}/approve", s.handleDecideDisputeResolution(true))
			r.Post("/dispute-resolutions/{id}/reject", s.handleDecideDisputeResolution(false))
			// **الطوارئُ مجموعةً** — ولا تُغلق بمرور الوقت: طارئٌ يختفي وحدَه
			// يُنسى، **ومن سأل عنه بعد يومين لم يجد من يقول ماذا جرى.**
			r.Get("/emergencies", s.handleOpenEmergencies)
			r.Post("/emergencies/{id}/resolve", s.handleResolveEmergency)
			// **شريطُ الطوارئ وزرُّ «استلمتها»** — (قرارُ المالك ٢٠٢٦-١٠-٠٤).
			r.Get("/emergencies/banner", s.handleEmergencyBanner)
			r.Post("/emergencies/{id}/ack", s.handleAckEmergency)
			r.Post("/emergencies/stores/{id}/ack", s.handleAckStoreEmergency)
			// **غرفةُ الطوارئ** (قراراتُ المالك ٢٠٢٦-١٠-٠٤ — `emergency_room.go`): عدّادُ القائمة ·
			// طبقةُ الخريطة · صفحةُ الطارئ · خطواتُ الحلّ · سجلُّ الملاحظات.
			r.Get("/emergencies/count", s.handleEmergencyCount)
			r.Get("/emergencies/map", s.handleEmergencyMap)
			r.Get("/emergencies/{id}", s.handleEmergencyDetail)
			r.Post("/emergencies/{id}/driver-ok", s.handleEmergencyDriverOK)
			r.Post("/emergencies/{id}/outcome", s.handleEmergencyOutcome)
			r.Post("/emergencies/{id}/money", s.handleEmergencyMoney)
			r.Post("/emergencies/{id}/notes", s.handleEmergencyNote)
			// **الخسارةُ الفعلية من الدفتر** — لا من إعادة حسابٍ لما حُسب.
			r.Get("/reports/losses", s.handlePlatformLosses)
			// **وبضاعةٌ رجعت لمتجرها ولم تُعوَّض** — في «الخسائر والنزاعات» (قرارُ المالك
			// ٢٠٢٦-١٠-٠٥): الماليّةُ لا ترى لوحَ الطلبات. انظر `finance_section_handlers.go`.
			r.Get("/losses/goods-compensations", s.handleGoodsCompensations)
			// **وبحثُ «شحن محفظة» في الخزينة** — حقولٌ خمسةٌ لا ملفّ (قرارُ المالك ٢٠٢٦-١٠-٠٥).
			r.Get("/treasury/wallet-lookup", s.handleWalletLookup)
			// **والأرباحُ بتبويباتها** — (قرارُ المالك ٢٠٢٦-٠٨-١٦):
			// المنصّةُ والزبائنُ والمندوبون والسائقون والمتاجر.
			//
			// **وللمالك والماليّة** — فيها أنصبةُ الناس وأرباحُ المنصّة.
			r.Get("/profits", s.handleProfits)
			// **و«اليوميّة»: سطرٌ لكلّ يوم حساب** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — من حساب الكشف نفسِه.
			r.Get("/profits/daily", s.handleProfitsDaily)
			// ══════════════════════════════════════════════════════════
			// **قسمُ الخزينة الموحّد** — (قراراتُ المالك ٢٠٢٦-١٠-٠٤)
			// ══════════════════════════════════════════════════════════
			//
			// نظرةٌ عامّة · كشفٌ برصيدٍ جارٍ وتصدير · سحبُ الأدمن · صحّةُ الدفتر ·
			// صندوقُ المكتب والإغلاقُ اليوميّ · والموافقاتُ الموحّدة.
			r.Get("/treasury/overview", s.handleTreasuryOverview)
			r.Get("/treasury/statement", s.handleTreasuryStatement)
			r.Get("/treasury/statement/export", s.handleTreasuryStatementExport)
			// **تفصيلُ «ربح طلب #N» في الكشف** (قرارُ المالك ٢٠٢٦-١٠-١٥) — عرضٌ لا قيد.
			r.Get("/treasury/statement/orders/{id}", s.handleTreasuryOrderBreakdown)
			r.Get("/treasury/withdrawals", s.handleTreasuryWithdrawals)
			r.Post("/treasury/withdrawals", s.idempotent(s.handleTreasuryWithdraw))
			r.Get("/treasury/health", s.handleTreasuryHealth)
			r.Get("/cashbox", s.handleCashbox)
			r.Get("/cashbox/closes", s.handleListCashCloses)
			r.Post("/cashbox/closes", s.handleCreateCashClose)
			r.Post("/cashbox/closes/{id}/approve", s.handleDecideCashClose(true))
			r.Post("/cashbox/closes/{id}/reject", s.handleDecideCashClose(false))
			r.Post("/cashbox/shortfalls/{id}/resolve", s.handleResolveShortfall)
			r.Post("/cashbox/shortfalls/{id}/approve", s.handleDecideShortfall(true))
			r.Post("/cashbox/shortfalls/{id}/reject", s.handleDecideShortfall(false))
			// **رصيدُ البداية · إيداعُ المالك · تقريرُ الدرج** (قرارُ المالك ٢٠٢٦-١٠-١٥،
			// `treasury_drawer.go`).
			r.Post("/cashbox/opening", s.handleCashOpening)
			r.Post("/cashbox/deposits", s.idempotent(s.handleCashDeposit))
			r.Get("/cashbox/report", s.handleCashboxReport)
			// **سجلّ شام كاش اليدويّ** (قرارُ المالك ٢٠٢٦-١١-١٠، `shamcash_handlers.go`) — جانبيٌّ لا يمسّ
			// الدفترَ ولا صندوقَ السائق ولا الدرج.
			r.Get("/shamcash", s.handleShamcashList)
			r.Get("/shamcash/summary", s.handleShamcashSummary)
			r.Put("/shamcash/opening", s.handleShamcashOpening)
			r.Post("/shamcash/movements", s.handleShamcashAdd)
			r.Post("/shamcash/{id}/compensate", s.handleShamcashCompensate)
			r.Post("/shamcash/{id}/uncompensate", s.handleShamcashUncompensate)
			r.Post("/shamcash/{id}/not-arrived", s.handleShamcashNotArrived)
			r.Post("/shamcash/{id}/arrived", s.handleShamcashArrived)
			r.Post("/shamcash/{id}/void", s.handleShamcashVoid)
			// **طلبات شحن المحفظة بشام كاش** (قرار المالك ٢٠٢٦-١١-٢٥) — الموافقة بتحرّك الدفتر.
			r.Get("/shamcash-topups", s.handleListShamcashTopups)
			r.Post("/shamcash-topups/{id}/approve", s.handleApproveShamcashTopup)
			r.Post("/shamcash-topups/{id}/reject", s.handleRejectShamcashTopup)
			r.Get("/approvals", s.handleApprovals)
			// ══════════════════════════════════════════════════════════
			// **ومصروفاتُ التشغيل** — (قرارُ المالك ٢٠٢٦-٠٨-١٦)
			// ══════════════════════════════════════════════════════════
			//
			// **إيجارُ المكتب والرواتبُ والكهرباء** — كلفةُ تشغيلٍ
			// مخطَّطة، **لا خسارةَ عملٍ**. **وتخرج من الخزينة** بقرار
			// المالك: «مصروفٌ تابعٌ للمنصّة».
			//
			// **وللمالك والماليّة** — كسائر ما يمسّ المال.
			// **والقراءةُ محجوبةٌ عن العمليات كذلك** — **وموظّفُ
			// العمليات ليس طرفاً في المال**، وهو الفصلُ نفسُه المطبَّق
			// على الخزينة والخسائر وتعويض السائق.
			r.Get("/expenses", s.handleListExpenses)
			r.Get("/expenses/categories", s.handleExpenseCategories)
			r.Post("/expenses", s.handleCreateExpense)
			r.Post("/expenses/categories", s.handleSaveExpenseCategory)
			// **والترتيبُ كتابةٌ واحدة** (قرارُ المالك ٢٠٢٦-١٠-١٥).
			r.Post("/expenses/categories/reorder", s.handleReorderExpenseCategories)
			r.Post("/expenses/{id}/void", s.handleVoidExpense)
			// **قراراتُ المالك ٢٠٢٦-١٠-٠٤**: تصديرٌ بالمرشّحات · صورةُ إيصال ·
			// واقتراحاتٌ فوق السقف يوافق عليها شخصٌ آخر.
			r.Get("/expenses/export", s.handleExportExpenses)
			r.Post("/expenses/receipt", s.handleUploadExpenseReceipt)
			r.Get("/expense-requests", s.handleListExpenseRequests)
			r.Post("/expense-requests/{id}/approve", s.handleApproveExpenseRequest)
			r.Post("/expense-requests/{id}/reject", s.handleRejectExpenseRequest)
			r.Post("/drivers/{id}/settle", s.idempotent(s.handleDriverSettle))
			r.Group(func(r chi.Router) {
				// **وحارسُ الأدوار نُزع** — `ADG-2`: **السياسةُ
				// المركزيّةُ تحكم كلَّ مسارٍ بقدرته**، **وحارسٌ
				// بأسماء أدوارٍ فوقها يُعطّل دوراً مُنح.**
				// **وترتيبُ الأقسام بالسحب** — هو ترتيبُها عند الزبون.
				r.Put("/sections/order", s.handleOrderPlatformSections)
				r.Post("/sections", s.handleCreatePlatformSection)
				r.Patch("/sections/{id}", s.handleUpdatePlatformSection)
				r.Delete("/sections/{id}", s.handleDeletePlatformSection)
				r.Post("/users", s.handleAdminCreateUser)
				r.Patch("/users/{id}", s.handleAdminUpdateUser)
				r.Post("/users/{id}/password", s.handleAdminResetPassword)
				r.Post("/users/{id}/logout-all", s.handleAdminLogoutAll)
				// **قسمُ الحسابات** — قراراتُ المالك ٢٠٢٦-١٠-٠٤ (`accounts_users.go`).
				r.Post("/users/{id}/resend-welcome", s.handleAdminResendWelcome)
				r.Get("/phone-requests", s.handleListPhoneRequests)
				r.Post("/phone-requests/{id}/approve", s.handleDecidePhoneRequest(true))
				r.Post("/phone-requests/{id}/reject", s.handleDecidePhoneRequest(false))
				r.Get("/users/{id}/notes", s.handleUserNotes)
				r.Post("/users/{id}/notes", s.handleAddUserNote)
				r.Get("/users/{id}/cash-ban", s.handleUserCashBan)
				r.Post("/users/{id}/cash-ban/lift", s.handleLiftCashBan)
				r.Post("/users/{id}/driver-ok", s.handleDriverOK)
				r.Patch("/users/{id}/vehicle", s.handleDriverVehicle)
				r.Patch("/users/{id}/cash-limit", s.handleDriverCashLimit)
				r.Post("/categories", s.handleCreateCategory)
				r.Patch("/categories/{id}", s.handleUpdateCategory)
				r.Delete("/categories/{id}", s.handleDeleteCategory)
				// **خياراتُ الصنف الجاهزة لكلّ تصنيف** (قرارُ المالك ٢٠٢٦-١٠-٢٧).
				r.Get("/option-presets", s.handleAdminOptionPresets)
				r.Post("/option-presets", s.handleAdminSaveOptionPreset)
				r.Patch("/option-presets/{id}", s.handleAdminSaveOptionPreset)
				r.Delete("/option-presets/{id}", s.handleAdminDeleteOptionPreset)
				r.Post("/merchants", s.handleCreateMerchant)
				r.Patch("/merchants/{id}", s.handleUpdateMerchant)
				// **حذفٌ نهائيٌّ لمتجرٍ بلا طلب** (قرارُ المالك ٢٠٢٦-١٠-٢٠).
				r.Delete("/merchants/{id}", s.handleDeleteMerchant)
				// **إعدادُ قراءة الأمين** — لفريق المنصّة (٢٠٢٦-١٠-١٩).
				r.Get("/merchants/{id}/price-sync", s.handleAdminPriceSyncGet)
				r.Put("/merchants/{id}/price-sync", s.handleAdminPriceSyncPut)
				// **موظّفو المتجر ورقمُ الطلبات بحسب الدوام** (قرارُ المالك ٢٠٢٦-١٠-٢٠).
				r.Get("/merchants/{id}/staff", s.handleAdminListStaff)
				r.Post("/merchants/{id}/staff", s.handleAdminAddStaff)
				r.Delete("/merchants/{id}/staff/{staffID}", s.handleAdminRemoveStaff)
				r.Get("/merchants/{id}/order-phones", s.handleAdminGetOrderPhones)
				r.Put("/merchants/{id}/order-phones", s.handleAdminPutOrderPhones)
				// **وسعرُ صرف المتجر من ملفّه** (٢٠٢٦-١٠-١٢).
				r.Patch("/merchants/{id}/exchange-rate", s.handleAdminExchangeRate)
				// **تسويةُ مستحقّات المتجر نقداً/محفظةً** — merchant_settlement_handlers.go
				r.Patch("/merchants/{id}/settlement-method", s.handleSetMerchantSettlementMethod)
				// **«انضمّ متجر جديد» — و«لا ترسل» لمتجرٍ بعينه** — store_announce.go (٢٠٢٦-١٠-٢١).
				r.Get("/merchants/{id}/announce", s.handleAdminStoreAnnounce)
				r.Patch("/merchants/{id}/announce", s.handleAdminSetStoreAnnounce)
				// **إعدادُ المتاجر — مَن ضبط ومَن لم يضبط** — merchant_setup.go
				r.Get("/merchants-setup", s.handleMerchantSetupStatus)
				r.Post("/merchants/{id}/setup-reminder", s.handleMerchantSetupReminder)
				// **سقفُ دينِ «لدي توصيلة»** — merchant_delivery_handlers.go
				r.Get("/merchants/{id}/delivery-credit", s.handleAdminMerchantDeliveryCredit)
				r.Patch("/merchants/{id}/delivery-credit", s.handleAdminSetMerchantDeliveryCredit)
				r.Get("/merchants/{id}/cash-settlements", s.handleMerchantCashSettlements)
				r.Post("/merchant-cash-settlements/{id}/pay", s.handleMarkCashSettlementPaid)
				// **الحظرُ والعفو** — merchant_violations.go
				r.Get("/merchants/{id}/violations", s.handleMerchantViolations)
				r.Post("/merchants/{id}/warnings", s.handleIssueMerchantWarning)
				// **والإنذارُ على حسابٍ** — سائقاً كان أو زبوناً أو مندوباً.
				r.Post("/users/{id}/warnings", s.handleIssueUserWarning)
				r.Post("/merchants/{id}/suspend", s.handleSuspendMerchant)
				r.Post("/merchants/{id}/clear-violations", s.handleClearViolations)
				r.Post("/merchants/{id}/menu/sections", s.handleCreateSection)
				r.Patch("/menu/sections/{sectionID}", s.handleUpdateSection)
				r.Delete("/menu/sections/{sectionID}", s.handleDeleteSection)
				r.Post("/merchants/{id}/menu/items", s.handleCreateItem)
				// **إخفاء/إظهار كل أصناف المتجر دفعةً** (٢٠٢٦-١٢-٠٦) — للإدارة فقط.
				r.Post("/merchants/{id}/menu/availability", s.handleSetAllItemsAvailable)
				r.Put("/merchants/{id}/drinks", s.handleAdminSetDrinks)
				r.Patch("/menu/items/{itemID}", s.handleUpdateItem)
				r.Delete("/menu/items/{itemID}", s.handleDeleteItem)
				r.Put("/merchants/{id}/hours", s.handleSetHours)
				// **ودوامُ المنصّة وإيقافُها المؤقّت** — `PH`.
				// **ومن باب `/zones` نفسِه**: تهيئةُ تشغيلٍ عامّة،
				// **ولا قدرةَ جديدة.**
				r.Get("/platform/hours", s.handleGetPlatformHours)
				r.Put("/platform/hours", s.handleSetPlatformHours)
				r.Get("/platform/closure", s.handleGetServiceClosure)
				r.Put("/platform/closure", s.handleSetServiceClosure)
				// **وأوقاتُ المنطقة من باب المنطقة نفسِها** — `ZH`.
				r.Get("/zones/{id}/hours", s.handleGetZoneHours)
				r.Put("/zones/{id}/hours", s.handleSetZoneHours)
				r.Post("/zones", s.handleCreateZone)
				r.Patch("/zones/{id}", s.handleUpdateZone)
				r.Delete("/zones/{id}", s.handleDeleteZone)
				r.Post("/promos", s.handleCreatePromo)
				r.Post("/free-delivery", s.handleCreateFreeDelivery)
				// **متجرُ «رحّال غو» للجوائز** (قرارُ المالك ٢٠٢٦-١١-٢٤) — يُختار من صفحة الجوائز.
				r.Put("/prizes/store", s.handleSetPrizeStore)
				r.Patch("/free-delivery/{id}", s.handleUpdateFreeDelivery)
				r.Patch("/promos/{id}", s.handleUpdatePromo)
				r.Post("/banners", s.handleCreateBanner)
				r.Patch("/banners/{id}", s.handleUpdateBanner)
				r.Delete("/banners/{id}", s.handleDeleteBanner)
				// **والإعدادُ يُحرَس بقدرةٍ بحسب أثره** — والتصنيفُ
				// من دورةِ ٢١ لا يُخترَع ثانيةً (`settingCapability`).
				r.Put("/settings/{key}", s.handleSetSetting)
				// **ونمطُ حالِ التطبيق يكتب المفاتيحَ الأربعةَ معاً.**
				r.Post("/launch/preset", s.handleApplyLaunchPreset)
			})
		})
	})

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.Error(w, httpx.ErrNotFound)
	})

	return r
}

// allowedOrigins **من أين يُقبل النداء.**
//
// ══════════════════════════════════════════════════════════════════════
// **والنطاقُ يُقرأ من البيئة لا يُكتب في الشيفرة**
// ══════════════════════════════════════════════════════════════════════
//
// (قرارُ المالك ٢٠٢٦-٠٨-١٠: «نجهّز الموقع نرفعه على Render للتجربة، ثمّ
//
//	لاحقاً استضافةٌ حقيقيّةٌ ودومين».)
//
// **كان مكتوباً `https://*.rahalgo.com`** — ولا يُقلع عليه رفعٌ تجريبيّ:
// عنوانُ Render شيءٌ آخر، **فيُحجب كلُّ نداءٍ من الويب إلى المحرّك**
// والشاشةُ تُقرأ فارغةً بلا خطأٍ مفهوم.
//
// **وبيعُ النسخ يجعلها ألزم**: نسخةُ الشام نطاقُها هي، **ونطاقٌ مكتوبٌ في
// الشيفرة يعني بناءً لكلّ مشترٍ.**
//
// # وفراغُ المتغيّر في الإنتاج لا يُفتح للكلّ
//
// **`*` تعني أنّ أيَّ موقعٍ في الشبكة يستطيع مناداةَ محرّكك بجلسة زائره.**
// فإن لم يُضبط شيءٌ **يُغلق الباب** — ويُقال في السجلّ عند الإقلاع.
//
// **والتطويرُ يبقى مفتوحاً للمنافذ المحلّيّة** — لا شيءَ يُضبط على جهاز.
func (s *Server) allowedOrigins() []string {
	if s.cfg.Env == "development" {
		return []string{"http://localhost:*", "http://127.0.0.1:*"}
	}
	if len(s.cfg.WebOrigins) > 0 {
		return s.cfg.WebOrigins
	}
	// ══════════════════════════════════════════════════════════════════
	// **وقائمةٌ فارغةٌ تفتح البابَ للجميع — لا تغلقه**
	// ══════════════════════════════════════════════════════════════════
	//
	// **قِيس ٢٠٢٦-٠٨-١٠**: أُقلع المحرّكُ في وضع الإنتاج بلا `WEB_ORIGINS`،
	// **فردّ `Access-Control-Allow-Origin: *` لكلّ نطاقٍ سُئل** — والمكتبةُ
	// تقرأ الفراغَ «بلا قيدٍ» لا «بلا سماح».
	//
	// **وهو أخطرُ ما يقع في نسيان متغيّر**: أيُّ موقعٍ في الشبكة ينادي
	// محرّكَك بجلسة زائره. **ونسيانُه وارد** — قيمتُه لا تُعرف قبل أوّل
	// نشرةٍ للويب.
	//
	// **فيُردّ نطاقٌ لا يطابق شيئاً** — بابٌ مغلقٌ بصوتٍ عالٍ في السجلّ.
	s.logger.Error("WEB_ORIGINS غير مضبوط في الإنتاج — كلُّ نداءٍ من المتصفّح سيُحجب")
	return []string{"https://origins.not.configured.invalid"}
}

// SettleMissedReferrals **يصرف ما فات من مكافآت الدعوة** — يُنادى مرّةً عند إقلاع المحرّك
// (٢٠٢٦-١٠-٠٦). انظر `referrals.SettlePendingVerified`.
func (s *Server) SettleMissedReferrals(ctx context.Context) int {
	return s.referrals.SettlePendingVerified(ctx)
}
