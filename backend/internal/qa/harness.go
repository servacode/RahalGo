// Package qa **منظومةُ الاختبار الآليّ — الطبقةُ التي تقود النظامَ لا تقرؤه.**
//
// (قرارُ المالك ٢٠٢٦-٠٨-١٩: «المشكلةُ الأساسيّة أنّ المشروع لا يحتوي على
//
//	منظومة اختبارٍ احترافيّةٍ دائمةٍ وقابلةٍ لإعادة التشغيل… لا أريد أن
//	تعتمد على قراءة الكود، أو grep، أو أن أضغط أنا شخصيّاً على كلّ زر».)
//
// # لماذا الموجّهُ الكاملُ لا خادمٌ مركَّبٌ باليد
//
// **اختباراتُ هذا المستودع تبني `Server{}` حقلاً حقلاً** — فتتخطّى
// الوسائطَ كلَّها: **التخويلَ ومنعَ التكرار وترجمةَ الأخطاء.** وهي حيث
// وقع BUG-002 بعينه: البابُ كان مسجَّلاً بلا لفّ، **والاختبارُ الذي
// ينادي المعالجَ رأسا لا يرى اللفّ أصلا.**
//
// **فيُركَّب هنا ما يُركَّب في `cmd/api` حرفاً بحرف** — ويُنادى عبر HTTP
// حقيقيّ. فما مرّ هنا مرّ بكلّ ما يمرّ به نداءُ الزبون.
//
// # ولا تمسّ الإنتاج
//
// **`testdb.Pool` يرفض قاعدةً لا ينتهي اسمُها بـ`_test`** — والحارسُ
// قائمٌ قبلنا. **وRedis في الذاكرة** (`miniredis`) فلا حدَّ إرسالٍ
// يتسرّب بين الاختبارات ولا خادمَ خارجيٌّ يلزم في CI.
//
// # والبياناتُ تُصنع ولا تُلتقط
//
// **اختبارٌ يقرأ «أوّلَ صنفٍ في السوق» يسقط يومَ يُحذف** — فكلُّ اختبارٍ
// يصنع ما يحتاجه بمعرّفاتٍ فريدة، **ويُنظّف بعده.**
package qa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/servacode/rahalgo/backend/internal/auth"
	"github.com/servacode/rahalgo/backend/internal/cashbox"
	"github.com/servacode/rahalgo/backend/internal/catalog"
	"github.com/servacode/rahalgo/backend/internal/config"
	"github.com/servacode/rahalgo/backend/internal/database"
	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/media"
	"github.com/servacode/rahalgo/backend/internal/notify"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/realtime"
	"github.com/servacode/rahalgo/backend/internal/server"
	"github.com/servacode/rahalgo/backend/internal/settings"
	"github.com/servacode/rahalgo/backend/internal/support"
	"github.com/servacode/rahalgo/backend/internal/testdb"
	"github.com/servacode/rahalgo/backend/internal/wallet"
)

// jwtSecret **سرٌّ ثابتٌ للاختبار وحدَه** — ولا يُقرأ من البيئة كي لا
// يرث اختبارٌ سرَّ إنتاجٍ من صدفةٍ مفتوحة.
const jwtSecret = "qa-harness-secret-not-for-production-use"

// seq **عدّادٌ يجعل كلَّ صفٍّ فريداً** — والوقتُ وحدَه يتصادم حين تعمل
// حزمتان في الثانية نفسها.
var seq atomic.Int64

func uniq(prefix string) string {
	return fmt.Sprintf("%s%d%04d", prefix, time.Now().UnixNano()%1e10, seq.Add(1))
}

// uniqPhone **رقمٌ سوريٌّ صالحٌ لا سلسلةٌ فريدةٌ تشبه الرقم.**
//
// # وكانت هواتفُ الاختبار كلُّها مرفوضة
//
// كانت `uniq("+96390")` — **فتخرج بتسعةَ عشرَ رقماً بعد الزائد**،
// **وE.164 حدُّها خمسةَ عشر**. فيردّ `NormalizePhone` فراغاً، **وكلُّ
// ما يُبنى على رقمٍ مُطبَّعٍ يخرج فارغاً في كلّ اختبارٍ عندنا.**
//
// **ولم يكشفها شيءٌ لأنّ لا اختبارَ كان يقرأ رقماً مُطبَّعا** — كشفها
// أوّلُ اختبارٍ طلب رابطَ واتساب (`MDIS-010`، ٢٠٢٦-٠٨-٢٠).
//
// # ثمّ ضاقت المساحةُ فتصادمت
//
// **وأُصلحت بـ`%08d` فصار المدى مئةَ مليون** — **وقاعدةُ الاختبار
// تراكم مستخدميها**: بلغوا سبعةً وستّين ألفاً في يوم، **فوقع أوّلُ
// تصادمٍ على `users_phone_key`** (٢٠٢٦-٠٨-٢٠).
//
// **وعطبٌ يظهر بعد ألوفٍ من الصفوف لا يظهر في أوّل تشغيل** — وهذا
// أخبثُ ما فيه.
//
// # فالمدى عشرةُ أرقامٍ لا ثمانية
//
// **وE.164 تسمح بأربعةَ عشرَ رقماً بعد الزائد** (`^\+[1-9][0-9]{7,14}$`)
// — **و`+9639` وعشرةٌ تعطي أربعةَ عشر**، وهو أقصى ما يُسمح.
//
// **والمدى عشرةُ مليارات** — فمليونُ صفٍّ يبقى احتمالُ تصادمه ضئيلا.
//
// **والأساسُ يُختار مرّةً لكلّ عمليّة** والعدّادُ يزيد عليه: **فلا
// تصادمَ داخل التشغيل الواحد أبداً**، والتصادمُ بين تشغيلين يحتاج أن
// يقع الأساسان في مدىً واحد.
// **ومئةُ مليونٍ لا عشرةُ مليارات** (٢٠٢٦-٠٩-١٣): **المحمولُ السوريُّ
// `+963` وتسعةٌ تبدأ بـ9** — **وما زاد ليس رقماً سوريّاً ولو قبلته
// E.164.** **ومُعامَلٌ لا يقبله المنتَجُ لا يقيس المنتَج.**
var phoneBase = time.Now().UnixNano() % 1e8

func uniqPhone() string {
	n := (phoneBase + seq.Add(1)*7) % 1e8
	return fmt.Sprintf("+9639%08d", n)
}

// Harness **النظامُ كلُّه خلف عنوانٍ واحد.**
type Harness struct {
	T    *testing.T
	Pool *pgxpool.Pool
	Srv  *httptest.Server
	// Orders خدمةُ الطلبات — **لنداءِ ما لا مسارَ شبكةٍ له**، كجولةِ
	// إنذارِ الراصد.
	Orders *orders.Service
	// API خادمُ المحرّك نفسُه — **لنداءِ ما لا يمرّ بشبكة**، ككانسِ
	// الخلفيّة. **ولا يُنادى به ما له مسارٌ عبر الشبكة.**
	API *server.Server
	// Hub **مركزُ البثّ** — يُكشَف في `P-7` لالتقاط ما يصل المستلمَ فعلاً.
	//
	// **ولا يكفي أن يُتحقَّق أنّ `publishOrder` نُوديت** (البند ٣١):
	// **الاشتراكُ ثمّ الفعلُ ثمّ قراءةُ ما وصل** هو الدليل.
	Hub *realtime.Hub
	// MediaDir مجلَّدُ الوسائط لهذا المِسنَد — **ليكتب فيه الفحصُ ملفّاً
	// حقيقيّاً**، فاختبارُ إذنٍ على ملفٍّ غيرِ موجودٍ يقرأ `404` نجاحاً
	// وهو عدم.
	MediaDir string
	tokens   *auth.TokenIssuer
	// rdb **الذاكرةُ نفسُها** — يُكشَف في `P-0` لتجربة `R16`.
	//
	// **واختبارُ إبطالِ جلسةٍ يحتاج أن يكتب المفتاحَ كما يكتبه المحرّك**
	// — **ونداءُ مسارٍ داخليٍّ يثبت أنّ الدالّةَ نُوديت لا أنّ الوسيطَ
	// يقرؤها.**
	rdb *redis.Client
	// Identity **خدمةُ الهويّة نفسُها** — تُكشَف لتُحقَن بجسرِ الإعدادات
	// **كما يحقنه `main.go`** (`CUST-DEF-001`). **والعُدّةُ لا تحقنه من
	// تلقاء نفسها** — فمن احتاج إعداداتِ الهويّة من القاعدة حقنه في فحصه.
	Identity *identity.Service
	// Settings **مخزنُ الإعدادات نفسُه** — الجسرُ الذي يحقنه `main.go`.
	Settings *settings.Store
}

// Redis **ذاكرةُ هذا المِسنَد.**
func (h *Harness) Redis() *redis.Client { return h.rdb }

// TokenWithSession **توكنٌ يحمل معرّفَ جلسة** — `P-0` البند ٣٠.
//
// # ولماذا لا يكفي `NewUser`
//
// **`NewUser` يُصدر توكناً بمعرّفِ جلسةٍ فارغ** — **و`SessionRevoked`
// تردّ `false` فوراً للفارغ** (`service.go:746`). **فاختبارُ إبطالٍ
// عليه يمرّ دائماً ولا يثبت شيئاً.**
func (h *Harness) TokenWithSession(userID, sid string, roles ...string) string {
	h.T.Helper()
	tok, _, err := h.tokens.IssueAccess(userID, roles, sid)
	if err != nil {
		h.T.Fatalf("qa: تعذّر إصدارُ توكنٍ بجلسة: %v", err)
	}
	return tok
}

// New **يُقلع النظامَ لاختبارٍ واحد** — ويُطفأ بعده كاملاً.
func New(t *testing.T) *Harness { return NewWith(t) }

// NewWith كالسابقة بخياراتِ تركيب — **`P-7`.**
//
// **ولا خيارَ يُمرَّر في الإنتاج** (`cmd/api` بلا تبديل)، **فما يُبنى هنا
// بلا خياراتٍ هو ما يُبنى هناك.**
func NewWith(t *testing.T, opts ...server.Option) *Harness {
	t.Helper()
	return build(t, testdb.Pool(t), opts...)
}

// NewStaging **مِسنَدٌ بهويّة التجهيز** — `APP_ENV=staging` و`RAHALGO_STAGING=1` معاً، **فتُسجَّل
// جسورُ QA** (`/api/v1/qa/*`) كما على صندوق التجهيز. **ولا غيرُ ذلك يتبدّل.** (شهادةُ جسر النموذج ٢.)
func NewStaging(t *testing.T) *Harness {
	t.Helper()
	t.Setenv("RAHALGO_STAGING", "1")
	return buildEnv(t, testdb.Pool(t), "staging")
}

func build(t *testing.T, pool *pgxpool.Pool, opts ...server.Option) *Harness {
	t.Helper()
	return buildEnv(t, pool, "test", opts...)
}

func buildEnv(t *testing.T, pool *pgxpool.Pool, env string, opts ...server.Option) *Harness {
	t.Helper()
	// **ولا يبقى ختمُ النموذج ١ من تشغيلٍ انقطع** (`LegacyMoneyModel`) — وإلّا صار كلُّ طلبٍ بعده قديماً بصمت.
	if _, err := pool.Exec(context.Background(), `DROP TRIGGER IF EXISTS qa_legacy_money_model ON orders`); err != nil {
		t.Fatalf("qa: تعذّر رفعُ ختم النموذج ١: %v", err)
	}

	// ══════════════════════════════════════════════════════════════
	// **وذاكرةٌ حقيقيّةٌ حين تُطلَب** — `P-0` البند ٣٠
	// ══════════════════════════════════════════════════════════════
	//
	// **`miniredis` لا تُسقَط** — **و`R16` تسأل ماذا يفعل التوثيقُ حين
	// تسقط `Redis`.** **ولا جواب إلّا بإسقاطها فعلاً.**
	//
	// **والافتراضُ لم يتبدّل**: **من لم يطلب ذاكرةً حقيقيّةً يأخذ
	// `miniredis` كما كان**، فلا خادمَ خارجيٌّ يلزم في كلّ تشغيل.
	var rdb *redis.Client
	if addr := os.Getenv("QA_REAL_REDIS_ADDR"); addr != "" {
		// **وبمهل الخادم الحيّ نفسِها** — فيُقاس ما يقع في الإنتاج (`database.TuneRedis`).
		ropts := &redis.Options{Addr: addr}
		database.TuneRedis(ropts)
		rdb = redis.NewClient(ropts)
	} else {
		mr := miniredis.RunT(t)
		rdb = redis.NewClient(&redis.Options{Addr: mr.Addr()})
	}
	t.Cleanup(func() { _ = rdb.Close() })

	// ══════════════════════════════════════════════════════════════════
	// **والخطأُ يُكتب في سجلّ الاختبار لا يُرمى**
	// ══════════════════════════════════════════════════════════════════
	//
	// **كان `io.Discard`** — **فخمسُمئةٍ تقع في الاختبار ولا تترك أثراً**:
	// المعالِجُ يسجّل `internal error` بسببها (`respondErr`)، **والسجلُّ
	// يُرمى** فيبقى في يد القارئ رمزٌ ورسالةٌ عامّةٌ ولا شيء.
	//
	// **وقِيس ٢٠٢٦-٠٩-٢٩**: سقط `TestD4` ثلاثَ مرّاتٍ في دوراتٍ كاملةٍ
	// بـ٥٠٠ **ولم يُعرَف سببُها**، ويمرّ في ستِّ تشغيلاتٍ منفردة. **وبحثٌ
	// عن علّةٍ بلا سجلّ بحثٌ في الظلام.**
	//
	// **و`t.Log` يظهر عند السقوط وحدَه** — فلا يُغرق المخرَجَ في النجاح،
	// **ويُسلّم السببَ حين يُطلب.** (و`t.Logf` آمنٌ من عدّة خيوطٍ.)
	//
	// **ومستوى الخطأ وحدَه** — لا إغراقَ بالمعلومات.
	logw := &testLogWriter{t: t}
	// **ويُوقَف مع الاختبار** — خيطٌ خلفيٌّ يسجّل بعد انتهائه يُسقط
	// العمليّةَ كلَّها بذعر.
	t.Cleanup(logw.stop)
	quiet := slog.New(slog.NewTextHandler(logw, &slog.HandlerOptions{Level: slog.LevelError}))
	tokens := auth.NewTokenIssuer(jwtSecret, 15*time.Minute)
	sender := &notify.DevSender{Logger: quiet}

	identitySvc := identity.NewService(identity.NewRepo(pool), rdb, tokens, sender, jwtSecret, quiet)
	settingsStore := settings.NewStore(pool)
	// **ووضعُ الخادم الحيّ لاختبار التحمّل** — الإعداداتُ في الذاكرة (load_test.go).
	if os.Getenv("QA_PROD_MODE") != "" {
		settingsStore.EnableCache(2 * time.Second)
	}
	walletSvc := wallet.NewService(pool)
	cashboxSvc := cashbox.NewService(pool, settingsStore)
	hub := realtime.NewHub(quiet)
	ordersSvc := orders.NewService(pool, identitySvc, walletSvc, cashboxSvc, hub, quiet)
	catalogSvc := catalog.NewService(pool, identitySvc)
	supportSvc := support.NewService(pool, identitySvc, walletSvc)
	// **ومخزنُ الإعدادات كما في الإقلاع** (`cmd/api/main.go`) — كان الدعمُ هنا بلا مخزنٍ فيقرأ
	// سقفَ الشكوى من الفهرس وحدَه، **فلا يبلغه ما يضبطه اختبار.**
	supportSvc.SetSettings(settingsStore)
	// **ومجلَّدُ الوسائط يُحفَظ ليكتب فيه الفحصُ ملفّاً حقيقيّاً** —
	// **واختبارُ إذنٍ على ملفٍّ غيرِ موجودٍ يقرأ `404` نجاحاً وهو عدم.**
	mediaDir := t.TempDir()
	// **وسرُّ توقيع الوسائط كما في الإقلاع** — `D13`.
	media.SetSigningKey("qa-media-secret")
	mediaSvc, err := media.NewService(pool, mediaDir)
	if err != nil {
		t.Fatalf("qa: تعذّر تركيبُ خدمة الوسائط: %v", err)
	}

	cfg := &config.Config{Env: env, JWTSecret: jwtSecret}
	s := server.New(cfg, quiet, pool, rdb, tokens, identitySvc, catalogSvc,
		settingsStore, walletSvc, ordersSvc, cashboxSvc, supportSvc, mediaSvc, hub,
		func() map[string]any { return map[string]any{"provider": "test"} },
		func(context.Context) error { return nil },
		func() {}, opts...)

	if os.Getenv("QA_PROD_MODE") != "" {
		wctx, wcancel := context.WithCancel(context.Background())
		t.Cleanup(wcancel)
		s.StartDBWatch(wctx)
	}
	ts := httptest.NewServer(s.Router())
	t.Cleanup(ts.Close)

	seedZone(t, pool)
	ownPushQueue(t, pool)
	return &Harness{T: t, Pool: pool, Srv: ts, API: s, Orders: ordersSvc, Hub: hub, MediaDir: mediaDir, tokens: tokens, rdb: rdb,
		Identity: identitySvc, Settings: settingsStore}
}

// ══════════════════════════════════════════════════════════════════════
// **من خلّف عملاً في صفّ الدفع نظّفه** — `XG-41C`
// ══════════════════════════════════════════════════════════════════════
//
// # ما كان يقع
//
// **`fanOut` يأخذ الخمسين الأقدمَ** من `notifications WHERE push_pending`
// (`deliveryBatch`). **وفي الإنتاج تدور نبضةٌ كلَّ ثلاثين ثانيةً
// فتستهلك الصفَّ أوّلاً بأوّل** — **وفي الاختبار لا نبضةَ أصلاً**:
// `RunPushDeliveryWorker` لا يناديها إلّا `cmd/api`.
//
// **فيتراكم المعلَّق**: **٣٨٦٥ إشعاراً في نهاية `internal/qa`** مقيسةً
// على `ed8b43b5`. **وحين يتجاوز المتراكمُ خمسين لا تبلغ جولةُ الفحصِ
// إشعارَه أبداً** — **فلا صفَّ نقلٍ ولا نداءَ ناقل.**
//
// # والمالكُ هو المنتِج لا من يليه
//
// **القاعدةُ التي يعمل بها هذا المِسنَد**: **من أنشأ عملاً مشترَكاً
// دائماً استهلكه أو نظّفه قبل أن يراه غيرُه.**
//
// **فالتنظيفُ في خاتمة الفحص لا في مُفتَتَح ما بعده** — **وفرقُ ذلك
// ليس ذوقاً**: **فحصٌ يزرع معلَّقاً لنفسه ثمّ يبني مِسنَداً ثانياً
// كان يفقد زرعَه**، **والآن لا يفقده** — **ولا تُمسّ إلّا حالٌ صارت
// بلا صاحب.**
//
// # ولماذا الإطفاءُ صادق
//
// **`push_pending = false` لا تعني «فُرِّع فسُلِّم»**: **`fanOutOne`
// تطفئها في معاملتها ولو لم يكن للحساب جهازٌ واحد** — **فصفٌّ بلا
// أهدافٍ حالٌ صحيحةٌ في المنتَج** (وقيس في القاعدة: ألوفٌ منها).
//
// **وعملٌ خلّفه فحصٌ انتهى لا منفّذَ له في هذه العمليّة** — **فبقاؤه
// «معلَّقاً» هو الكذب، لا إطفاؤه.**
//
// # وحصريّةُ المِسنَد شرطُ صحّةِ هذا
//
// **لا `t.Parallel` في المستودع كلِّه** (صفرٌ مقيس)، **وقفلُ جلسةٍ في
// `testdb` يمنع ثنائيّتين على القاعدة نفسِها.** **فلا مِسنَدَ حيٌّ
// لغير هذا الفحص لحظةَ الخاتمة** — **ويحرس ذلك
// `TestXG41C_HarnessExclusivityIsEnforced`.**
//
// **ولا يُمَسّ منتَجٌ**: `deliveryBatch` كما هو، والنبضةُ كما هي.
func ownPushQueue(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(),
			`UPDATE notifications SET push_pending = false WHERE push_pending`); err != nil {
			t.Errorf("qa: تعذّر تنظيفُ صفّ الدفع الذي خلّفه هذا الفحص: %v", err)
		}
	})
}

// ══════════════════════════════════════════════════════════════════════
// **ومنطقةُ التسليم تُزرع — لا تُورَث**
// ══════════════════════════════════════════════════════════════════════
//
// (خطوةُ نظافة الاختبار، ٢٠٢٦-٠٨-٢٠.)
//
// **يومَ صارت القاعدةُ تبدأ نظيفةً سقط أربعةٌ وعشرون اختباراً دفعةً
// واحدة** — كلُّها تُنشئ طلباً. **وكانت تمرّ بمنطقةٍ خلّفها عملٌ سابق
// لا تعرفها ولا تنشئها.**
//
// **وهذا هو الاتّكاءُ على الركام بعينه**: اختبارٌ ينجح بما لم يكتبه،
// **فيسقط يومَ يُشغَّل على قاعدةٍ جديدة** — وهو ما يقع في CI أوّلَ
// مرّة.
//
// **والدبّوسُ في `orderBody` هو الرقّة** (`35.9506, 39.0094`) — فدائرةٌ
// حولها بخمسةٍ وعشرين كيلومتراً تغطّي كلَّ ما تطلبه الحزمة.
// seedZoneSQL **منطقةُ الحزمة** — تُزرع مرّةً، **وتُعاد بعد كلِّ اختبارٍ يُخلي التغطية**
// (`wipeZones`): منذ `0556` صار حذفُ المناطق يمرّ فعلاً، **فلا تبقى بعده ركامُ مناطقَ تغطّي عنها.**
const seedZoneSQL = `
			INSERT INTO delivery_zones (name, center, radius_m, delivery_fee, min_order, active)
			SELECT 'منطقة QA',
			       ST_SetSRID(ST_MakePoint(39.0094, 35.9506), 4326)::geography,
			       25000, 100, 0, true
			WHERE NOT EXISTS (SELECT 1 FROM delivery_zones WHERE name = 'منطقة QA')`

func seedZone(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	// **ومرّةً واحدةً في العمليّة** — لا في كلّ اختبار.
	zoneOnce.Do(func() {
		_, zoneErr = pool.Exec(context.Background(), seedZoneSQL)
	})
	if zoneErr != nil {
		t.Fatalf("qa: تعذّر زرعُ منطقة التسليم: %v", zoneErr)
	}
}

var (
	zoneOnce sync.Once
	zoneErr  error
)

// --- النداء ---------------------------------------------------------

// Res **ردٌّ مقروءٌ بلا تكرارِ فكِّ ترميز.**
type Res struct {
	Code int
	Body []byte
	// Head ترويساتُ الردّ.
	//
	// **وأُضيفت في `P-5`**: عقدُ منعِ التكرار يُعلَن بترويسة
	// `Idempotent-Replay`، **واختبارٌ لا يقرؤها يحكم على الردّ بجسمه
	// وحدَه** — فلا يفرّق بين عملٍ جديدٍ وإعادةِ جوابٍ قديم.
	Head http.Header
}

// Replay أهذا الردُّ إعادةُ جوابٍ محفوظٍ لمفتاحٍ سبق.
func (r Res) Replay() bool { return r.Head.Get("Idempotent-Replay") == "true" }

// JSON **يفكّ غلافَ `{"data": …}`** — وهو غلافُ كلّ ردٍّ في هذا المحرّك.
func (r Res) JSON() map[string]any {
	var env struct {
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(r.Body, &env) == nil && env.Data != nil {
		return env.Data
	}
	var raw map[string]any
	_ = json.Unmarshal(r.Body, &raw)
	return raw
}

// Err **رمزُ الخطأ كما يقرؤه التطبيق** — لا نصُّه.
func (r Res) Err() string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(r.Body, &e)
	return e.Error.Code
}

func (r Res) String() string { return fmt.Sprintf("%d %s", r.Code, strings.TrimSpace(string(r.Body))) }

// Call **نداءٌ خامٌ بترويسات** — وبه تُبنى كلُّ المساعدات.
func (h *Harness) Call(method, path, token string, body any, headers map[string]string) Res {
	h.T.Helper()
	if method == "POST" && strings.HasPrefix(path, "/api/v1/driver/orders/") && strings.HasSuffix(path, "/accept") {
		h.standAtPickup(token, strings.TrimSuffix(strings.TrimPrefix(path, "/api/v1/driver/orders/"), "/accept"))
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			h.T.Fatalf("qa: تعذّر ترميزُ الجسم: %v", err)
		}
		rdr = strings.NewReader(string(b))
	}
	req, err := http.NewRequest(method, h.Srv.URL+path, rdr)
	if err != nil {
		h.T.Fatalf("qa: نداءٌ معطوب: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	// ══════════════════════════════════════════════════════════════
	// **وإثباتُ التأكيد يُصنَع عند الباب** — `ADG-3`
	// ══════════════════════════════════════════════════════════════
	//
	// **إلّا حين يُمرَّر صراحةً** — **ففحوصُ `ADG-3` ترسل ما تريد
	// قياسَه**: بلا إثباتٍ، أو بإثباتٍ لغيره، أو بمستهلَك.
	//
	// **وفحصٌ يقيس عقداً آخرَ لا يُطالَب ببناء نموذج تأكيد** —
	// انظر `step_up_harness.go`.
	if _, given := headers["X-Step-Up"]; !given && token != "" {
		if g := h.mintStepUp(method, path, token, bodyBytes(body)); g != "" {
			req.Header.Set("X-Step-Up", g)
		}
	}
	resp, err := h.Srv.Client().Do(req)
	if err != nil {
		h.T.Fatalf("qa: تعذّر النداء %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return Res{Code: resp.StatusCode, Body: b, Head: resp.Header.Clone()}
}

func (h *Harness) GET(path, token string) Res { return h.Call("GET", path, token, nil, nil) }
func (h *Harness) DEL(path, token string) Res { return h.Call("DELETE", path, token, nil, nil) }
func (h *Harness) POST(path, token string, body any) Res {
	return h.Call("POST", path, token, body, nil)
}
func (h *Harness) PATCH(path, token string, body any) Res {
	return h.Call("PATCH", path, token, body, nil)
}

// POSTKey **نداءُ إنشاءٍ بمفتاحِ منعِ التكرار** — وهو نصفُ العقد الذي
// نُسي في التطبيق (BUG-001).
func (h *Harness) POSTKey(path, token, key string, body any) Res {
	return h.Call("POST", path, token, body, map[string]string{"Idempotency-Key": key})
}

// --- المصانع --------------------------------------------------------

// User **حسابٌ جاهزٌ بتوكنِه** — ولا يمرّ برمزِ واتساب.
//
// **ورمزُ التوثيق ليس موضوعَ كلّ اختبار**: من أراد اختبارَ IDOR لا يريد
// أن يسقط اختبارُه لأنّ حدَّ الإرسال بلغ حدَّه.
type User struct {
	ID    string
	Phone string
	Name  string
	Roles []string
	Token string
}

// NewUser **يصنع حساباً بدورٍ ويُصدر توكنَه.**
//
// # وموثَّقٌ على واتساب
//
// **قاعدةُ عملٍ حقيقيّةٌ اكتشفها الهيكلُ ٢٠٢٦-٠٨-١٩**: الطلبُ يُردّ
// بـwhatsapp_required ما لم يكن الحسابُ موثَّقا. **ولم تكن مكتوبةً في
// وثيقة** — وهذا أوّلُ ما كشفته المنظومة.
func (h *Harness) NewUser(role string) *User {
	h.T.Helper()
	phone := uniqPhone()
	name := "QA " + role
	var id string
	err := h.Pool.QueryRow(context.Background(), `
		INSERT INTO users (phone, full_name, status, whatsapp_phone, whatsapp_verified_at)
		VALUES ($1, $2, 'active', $1, now()) RETURNING id::text`, phone, name).Scan(&id)
	if err != nil {
		h.T.Fatalf("qa: تعذّر إنشاءُ مستخدم: %v", err)
	}
	roles := []string{role}
	if role != "" {
		_, err = h.Pool.Exec(context.Background(), `
			INSERT INTO user_roles (user_id, role_code) VALUES ($1::uuid, $2)
			ON CONFLICT DO NOTHING`, id, role)
		if err != nil {
			h.T.Fatalf("qa: تعذّر إسنادُ الدور %q: %v", role, err)
		}
	}
	h.T.Cleanup(func() {
		_, _ = h.Pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1::uuid`, id)
	})
	// ══════════════════════════════════════════════════════════════
	// **وجلسةٌ دائمةٌ كما في الإنتاج** — `ADG-1`
	// ══════════════════════════════════════════════════════════════
	//
	// **كان المِسنَدُ يُصدر توكناً بمعرّفِ جلسةٍ فارغ** — **وصنفٌ لا
	// تُنتجه المنصّة**: `issueSession` ينادي `StoreRefresh` قبل
	// الإصدار فلكلّ توكنٍ حقيقيٍّ صفٌّ دائم.
	//
	// **ولم يكن يضرّ حتّى صار التخويلُ يقرأ القاعدة**: **لا جلسةَ ⇒
	// لا أدوارَ ولا قدرات** — **فتوكنُ أدمنٍ لا يدخل بابَ الإدارة.**
	//
	// **والفحصُ الذي يقيس بصنفٍ لا يقع في الإنتاج يقيس شيئاً آخر.**
	var sid string
	if err := h.Pool.QueryRow(context.Background(), `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at, client)
		VALUES ($1::uuid, $2, now() + interval '30 days', 'web')
		RETURNING session_id::text`,
		id, "qa-nu-"+id).Scan(&sid); err != nil {
		h.T.Fatalf("qa: تعذّر إنشاءُ جلسة: %v", err)
	}
	tok, _, err := h.tokens.IssueAccess(id, roles, sid)
	if err != nil {
		h.T.Fatalf("qa: تعذّر إصدارُ التوكن: %v", err)
	}
	return &User{ID: id, Phone: phone, Name: name, Roles: roles, Token: tok}
}

// Customer **زبونٌ جاهز** — أشيعُ ما تحتاجه الاختبارات.
func (h *Harness) Customer() *User { return h.NewUser("customer") }

// TokenFor **توكنٌ بأدوارٍ مصنوعة** — لاختبار حراسة الأدوار.
func (h *Harness) TokenFor(userID string, roles ...string) string {
	h.T.Helper()
	tok, _, err := h.tokens.IssueAccess(userID, roles, "")
	if err != nil {
		h.T.Fatalf("qa: تعذّر إصدارُ التوكن: %v", err)
	}
	return tok
}

// ExpiredToken **توكنٌ منتهٍ** — يُصدَر بمُصدِرٍ عمرُه سالب.
func (h *Harness) ExpiredToken(userID string, roles ...string) string {
	h.T.Helper()
	past := auth.NewTokenIssuer(jwtSecret, -time.Minute)
	tok, _, err := past.IssueAccess(userID, roles, "")
	if err != nil {
		h.T.Fatalf("qa: تعذّر إصدارُ توكنٍ منتهٍ: %v", err)
	}
	return tok
}

// Item **صنفٌ في قسمٍ لمتجرٍ فعّال** — الحدُّ الأدنى لطلبٍ صحيح.
type Item struct {
	ID         string
	SectionID  string
	MerchantID string
	Name       string
	Cost       int64
}

// NewItem **يصنع متجراً وقسماً وصنفاً** بسعرٍ معلوم.
//
// **والسعرُ يُمرَّر لأنّ اختبارَ الحسابِ يحتاج رقماً يعرفه** — واختبارٌ
// يقرأ السعرَ من الصفّ الذي أنشأه لا يكشف خطأً في الحساب.
func (h *Harness) NewItem(cost int64) *Item {
	h.T.Helper()
	ctx := context.Background()
	owner := h.NewUser("merchant")

	// **وكلُّ متجرٍ في تصنيف** — قيدٌ في القاعدة، فيُصنع معه.
	var categoryID string
	if err := h.Pool.QueryRow(ctx, `
		INSERT INTO categories (name, active) VALUES ($1, true) RETURNING id::text`,
		uniq("تصنيف QA ")).Scan(&categoryID); err != nil {
		h.T.Fatalf("qa: تعذّر إنشاءُ تصنيف: %v", err)
	}

	var merchantID string
	err := h.Pool.QueryRow(ctx, `
		INSERT INTO merchants (name, owner_user_id, category_id, status, location,
		                       city_id, settlement_method)
		VALUES ($1, $2::uuid, $3::uuid, 'active',
		        ST_SetSRID(ST_MakePoint($5::float8, $4::float8), 4326)::geography,
		        -- **ومتجرُ المِسنَد يشتقّ مدينتَه بالتعبير المركزيّ نفسِه.**
		        --
		        -- **ومِسنَدٌ يصنع متاجرَ بلا مدنٍ يُخفي العطبَ عن كلّ فحصٍ
		        -- يتصفّح بموضع** — **فيمرّ الأخضرُ والسوقُ خالٍ على الجهاز.**
		        `+catalog.CityOfPointSQL(4, 5)+`, 'wallet')
		RETURNING id::text`,
		uniq("متجر QA "), owner.ID, categoryID, 35.9506, 39.0094).Scan(&merchantID)
	if err != nil {
		h.T.Fatalf("qa: تعذّر إنشاءُ متجر: %v", err)
	}

	var sectionID string
	err = h.Pool.QueryRow(ctx, `
		INSERT INTO platform_sections (name, active)
		VALUES ($1, true) RETURNING id::text`, uniq("قسم QA ")).Scan(&sectionID)
	if err != nil {
		h.T.Fatalf("qa: تعذّر إنشاءُ قسم: %v", err)
	}

	var itemID string
	itemName := uniq("صنف QA ")
	err = h.Pool.QueryRow(ctx, `
		INSERT INTO menu_items (merchant_id, platform_section_id, name,
		                        price, merchant_price, available, approved)
		VALUES ($1::uuid, $2::uuid, $3, $4, $4, true, true) RETURNING id::text`,
		merchantID, sectionID, itemName, cost).Scan(&itemID)
	if err != nil {
		h.T.Fatalf("qa: تعذّر إنشاءُ صنف: %v", err)
	}

	h.T.Cleanup(func() {
		_, _ = h.Pool.Exec(ctx, `DELETE FROM menu_items WHERE id = $1::uuid`, itemID)
		_, _ = h.Pool.Exec(ctx, `DELETE FROM platform_sections WHERE id = $1::uuid`, sectionID)
		_, _ = h.Pool.Exec(ctx, `DELETE FROM merchants WHERE id = $1::uuid`, merchantID)
		_, _ = h.Pool.Exec(ctx, `DELETE FROM categories WHERE id = $1::uuid`, categoryID)
	})
	return &Item{ID: itemID, SectionID: sectionID, MerchantID: merchantID,
		Name: itemName, Cost: cost}
}

// Setting **يضبط إعداداً ويُعيده بعد الاختبار** — والإعدادُ المتروكُ
// يسمّم كلَّ اختبارٍ بعده.
//
// # وجدولٌ خطأٌ بقي حتّى ناداه أوّلُ اختبار
//
// **كُتبت هذه الدالّةُ على جدولٍ اسمه `settings` ولا وجودَ له** — واسمُه
// `app_settings`. **وبقيت شهراً بلا منادٍ**، فلم يكشفها بناءٌ ولا فحص:
// **الشيفرةُ الميتةُ تُترجَم صحيحةً وهي كاذبة.** كشفها أوّلُ نداءٍ لها
// (CITY-011، ٢٠٢٦-٠٨-٢٠).
//
// **والقيمةُ `jsonb`** — فنصٌّ خامٌّ يُرفض، والرقمُ يُكتب رقماً.
func (h *Harness) Setting(key, value string) {
	h.T.Helper()
	ctx := context.Background()
	var old *string
	_ = h.Pool.QueryRow(ctx,
		`SELECT value::text FROM app_settings WHERE key = $1`, key).Scan(&old)
	if _, err := h.Pool.Exec(ctx, `
		INSERT INTO app_settings (key, value) VALUES ($1, $2::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, value); err != nil {
		h.T.Fatalf("qa: تعذّر ضبطُ الإعداد %q: %v", key, err)
	}
	h.T.Cleanup(func() {
		if old == nil {
			_, _ = h.Pool.Exec(ctx, `DELETE FROM app_settings WHERE key = $1`, key)
			return
		}
		_, _ = h.Pool.Exec(ctx,
			`UPDATE app_settings SET value = $2::jsonb WHERE key = $1`, key, *old)
	})
}

// LegacyMoneyModel **طلباتُ هذا الاختبار تُختم بالنموذج ١** — كطلبٍ أُنشئ قبل ٢٠٢٦-١٢-١١.
//
// **النموذج ٢ صار الوحيد** (قرارُ المالك ٢٠٢٦-١٢-١١) والمفتاحُ حُذف، **وفروعُ النموذج ١ باقيةٌ لطلبٍ
// قديمٍ مفتوحٍ ساعةَ النشر** — فاختباراتُها تبقى بزنادٍ في القاعدة يختم الطلبَ ١ عند إدراجه (لا شيفرةَ
// اختبارٍ في الإنتاج). **ويُرفع في الخاتمة** وعند بناء كلّ حزام (`buildEnv`).
func (h *Harness) LegacyMoneyModel() {
	h.T.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`CREATE OR REPLACE FUNCTION qa_legacy_money_model() RETURNS trigger LANGUAGE plpgsql AS $$
		 BEGIN NEW.money_model := 1; RETURN NEW; END $$`,
		`DROP TRIGGER IF EXISTS qa_legacy_money_model ON orders`,
		`CREATE TRIGGER qa_legacy_money_model BEFORE INSERT ON orders
		 FOR EACH ROW EXECUTE FUNCTION qa_legacy_money_model()`,
	} {
		if _, err := h.Pool.Exec(ctx, q); err != nil {
			h.T.Fatalf("qa: تعذّر ختمُ النموذج ١: %v", err)
		}
	}
	h.T.Cleanup(func() {
		_, _ = h.Pool.Exec(ctx, `DROP TRIGGER IF EXISTS qa_legacy_money_model ON orders`)
	})
}

// CountOrders **كم طلباً لهذا الزبون** — مقياسُ كلّ اختبارِ تكرار.
func (h *Harness) CountOrders(customerID string) int {
	h.T.Helper()
	var n int
	if err := h.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM orders WHERE customer_id = $1::uuid`, customerID).Scan(&n); err != nil {
		h.T.Fatalf("qa: تعذّر عدُّ الطلبات: %v", err)
	}
	return n
}

// Enabled **أتعمل هذه الحزمة؟** — تُستعمل في التقارير لا في التخطّي.
func Enabled() bool { return os.Getenv("TEST_DATABASE_URL") != "" }

// signWith **يوقّع توكناً بسرٍّ يُملى** — لاختبار التزوير وحدَه.
//
// **ولا يمرّ عبر `TokenIssuer`** عمداً: المُصدِرُ يحمل سرَّ الخادم،
// **واختبارُ التزوير يحتاج سرّاً غيرَه.**
func signWith(secret, userID string, roles []string) string {
	claims := jwt.MapClaims{
		"sub":   userID,
		"roles": roles,
		"exp":   time.Now().Add(time.Hour).Unix(),
		"iat":   time.Now().Unix(),
		"iss":   "rahalgo",
	}
	s, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	return s
}

// testLogWriter **يكتب سجلَّ الخادم في سجلّ الاختبار** — `t.Log` يظهر عند
// السقوط وحدَه.
//
// **ولا يُكتب إلى `io.Discard`** — **فخطأٌ يُسجَّل ثمّ يُرمى يترك القارئَ
// برمزٍ عامٍّ ولا سبب.** (قِيس ٢٠٢٦-٠٩-٢٩: ثلاثةُ سقوطٍ بـ٥٠٠ بلا سببٍ
// معروف.)
//
// **ويُحرس من الكتابة بعد انتهاء الاختبار**: خيطٌ خلفيٌّ (الراصدُ مثلاً)
// قد يسجّل بعد `t` انتهى، **و`t.Log` حينها يُسقط العمليّةَ كلَّها بذعر.**
type testLogWriter struct {
	t    *testing.T
	mu   sync.Mutex
	done bool
}

func (w *testLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.done {
		return len(p), nil
	}
	w.t.Logf("خادم: %s", bytes.TrimRight(p, "\n"))
	return len(p), nil
}

func (w *testLogWriter) stop() {
	w.mu.Lock()
	w.done = true
	w.mu.Unlock()
}

// standAtPickup **يضع السائقَ عند نقطة الالتقاط بموضعٍ طازج قبل أن يقبل.**
//
// **والقبولُ لا يقبل إلّا ما يُرى** (فحصُ الهجوم ٢٠٢٦-١٠-٠٥، بموافقة المالك): في
// «الأسرع» مع القرب لا يرى الطلبَ إلّا سائقٌ حديثُ الموضع داخلَ الحلقة — **وكانت
// اختباراتُ القبول تقبل بسائقٍ بلا موضع، وهو بعينه الثغرةُ التي سُدّت.** فيُوقَف
// السائقُ حيث يكون في الواقع، **ولا يُمَسّ ما سوى ذلك.** ومن أراد اختبارَ الرفض
// (`TestProximity_Accept*`) يناديه في حزمة الخادم بلا هذا التمهيد.
func (h *Harness) standAtPickup(token, orderID string) {
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(token, claims); err != nil {
		return
	}
	uid, _ := claims["sub"].(string)
	if uid == "" || orderID == "" {
		return
	}
	_, _ = h.Pool.Exec(context.Background(), `
		UPDATE users SET
			last_location = COALESCE((SELECT COALESCE(o.pickup_override, m.location, o.dropoff)
			                          FROM orders o LEFT JOIN merchants m ON m.id = o.merchant_id
			                          WHERE o.id::text = $2), last_location),
			last_location_at = now()
		WHERE id::text = $1`, uid, orderID)
}
