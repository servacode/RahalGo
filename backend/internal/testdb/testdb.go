// Package testdb يهيّئ قاعدة بيانات حقيقية للاختبارات.
//
// الخدمات المالية منطقها في SQL: قيود CHECK ومعاملات ذرّية وقيود فريدة. اختبارها
// بمحاكاة (mock) يختبر المحاكاة لا النظام — فنستعمل قاعدة حقيقية بالهجرات نفسها.
//
// يتخطّى الاختبار بهدوء إن لم تُضبط TEST_DATABASE_URL، فلا يُفشل بناء من لا
// قاعدة لديه — وCI يضبطها فتعمل الاختبارات كاملة.
package testdb

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/servacode/rahalgo/backend/internal/migrate"
)

// Pool مجمّع اتصالات لقاعدة الاختبار، أو تخطٍّ إن لم تكن مهيّأة.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL غير مضبوط — تُتخطّى اختبارات القاعدة")
	}
	// **حارس**: الاختبارات تُنشئ مستخدمين ومتاجر وطلبات وقيوداً مالية. تشغيلها
	// على قاعدة التطوير يلوّثها ببيانات تبدو حقيقية — وقد حدث فعلاً: خمس عشرة
	// نسخة من متجر اختبار غرقت واجهة الزبون، وقيود عمولة لطلبات لم تقع.
	// وأخطر منه احتمال تشغيلها على قاعدة إنتاج.
	//
	// فلا تقبل هذه الحزمة إلا قاعدة يقول اسمها إنها للاختبار. الشرط في الاسم لا
	// في العنوان لأن الاسم هو ما يكتبه الإنسان ويخطئ فيه.
	if !isTestDatabase(url) {
		t.Fatalf("TEST_DATABASE_URL لا يشير إلى قاعدة اختبار (يجب أن ينتهي اسمها بـ _test): %s",
			redactURL(url))
	}

	ctx := context.Background()
	// ══════════════════════════════════════════════════════════════════
	// **ومجمّعُ الفحص كمجمّع الإنتاج** (`NT`، ٢٠٢٦-٠٩-١٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **وافتراضُ `pgx` أربعةُ اتّصالاتٍ أو عددُ الأنوية** — **والإنتاجُ
	// على عشرين** (`database/postgres.go`).
	//
	// **وقِيس**: **تسعيرتان متزامنتان تمرّان وثلاثٌ تعلق حتّى مهلة
	// الخادم** — **والتسعيرةُ تمسك اتّصالين.**
	//
	// **فكلّما كبرت الحزمةُ سقطت فحوصُ التزامن بمهلةِ ثلاثين ثانية** —
	// **وهي تنجح وحدَها.** **وفحصٌ يسقط بحدّ أداته لا بعيبِ منتَجٍ
	// يُعلّم الناسَ ألّا يقرؤوا الأحمر.**
	//
	// **ولا يُخفي هذا عيباً**: **المنتَجُ يُقاس بما يشبه الإنتاج، لا
	// بأضيقَ منه.**
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("تعذّر قراءةُ عنوان قاعدة الاختبار: %v", err)
	}
	cfg.MaxConns = 20
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("تعذّر الاتصال بقاعدة الاختبار: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("قاعدة الاختبار لا تستجيب: %v", err)
	}
	prepare(t, url, pool)
	if _, err := migrate.Up(ctx, pool); err != nil {
		t.Fatalf("فشل تطبيق الهجرات: %v", err)
	}
	moneyBaselineOnce.Do(func() {
		moneyBaselineErr = moneyBaseline(ctx, pool)
	})
	if moneyBaselineErr != nil {
		t.Fatalf("تعذّر ضبطُ خطّ المال للاختبار: %v", moneyBaselineErr)
	}
	t.Cleanup(pool.Close)
	return pool
}

// ══════════════════════════════════════════════════════════════════════
// **خطُّ المال في قاعدة الاختبار: أجرةٌ افتراضيّةٌ صفرٌ وحصّةُ منصّةٍ صفر**
// ══════════════════════════════════════════════════════════════════════
//
// الهجرة `0585` (قرارُ المالك ٢٠٢٦-١٢-١١) تكتب الأجرةَ الافتراضيّة ١٥٠ وحصّةَ المنصّة ٣٥٪ — **وهي أرقامُ
// الإنتاج.** وآلافُ الاختبارات كُتبت على خطٍّ آخر: لا أجرةَ ولا حصّةَ حتّى يضبطهما الاختبارُ بنفسه (كما
// كانت القاعدةُ الفارغةُ قبلها). **فيُعاد هذا الخطُّ مرّةً بعد الهجرات في كلّ عمليّة** — وكلُّ اختبارٍ
// يمسّ الأجرةَ أو الحصّةَ يضبط ما يقيسه، **واختبارُ الهجرة نفسِها** (`UFEE`) يشغّل ملفَّها ويقرأ أرقامَها.
var (
	moneyBaselineOnce sync.Once
	moneyBaselineErr  error
)

func moneyBaseline(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO app_settings (key, value) VALUES
		    ('delivery.fee', '0'::jsonb), ('delivery.share_all', '0'::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now()`)
	return err
}

// isTestDatabase يتحقق أن اسم القاعدة ينتهي بـ_test.
func isTestDatabase(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	name := strings.TrimPrefix(u.Path, "/")
	return strings.HasSuffix(name, "_test")
}

// redactURL يحجب كلمة المرور قبل طباعة العنوان في رسالة خطأ.
func redactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "(عنوان غير صالح)"
	}
	if u.User != nil {
		u.User = url.User(u.User.Username())
	}
	return u.Redacted()
}

// NewUser ينشئ مستخدماً بهاتف فريد ويعيد معرّفه — لكل اختبار بياناته.
func NewUser(t *testing.T, pool *pgxpool.Pool, role string) string {
	t.Helper()
	ctx := context.Background()
	// **رقمٌ لا يتكرّر — لا رقمٌ يُرجى ألّا يتكرّر.**
	//
	// كان `random()` على ثمانِ خاناتٍ في قاعدةٍ فيها آلافُ المستخدمين المتراكمين
	// من تجاربَ سابقة. **واحتمالُ التصادم يكبر مع كلّ تشغيل**، فيسقط اختبارٌ
	// لا علاقةَ له بالأرقام برسالةِ `users_phone_key` — **ويُعاد تشغيلُه فيمرّ**،
	// فيُقرأ تقلّباً في الشبكة أو القاعدة ويُهمَل.
	//
	// **والتسلسلُ يقطع الشكّ**: القاعدةُ نفسُها تعطي الرقمَ التالي، فلا
	// اثنان يتفقان **ولو تشاركت حزمتان القاعدةَ في اللحظة نفسِها.**
	//
	// # وتسلسلٌ وحدَه لا يكفي
	//
	// (وقع ٢٠٢٦-٠٨-٠٧ في دفعة المال: سقط `TestRotation` بـ`users_phone_key`
	//  وهو لا يمسّ الأرقام.)
	//
	// **التسلسلُ يضمن ألّا يتكرّر ما يولّده هو** — ولا يعلم بمن سبقه.
	// وقاعدةُ الاختبار لا تُنظَّف: **خمسةٌ وأربعون ألفَ مستخدمٍ متراكمين**
	// وُلد كثيرٌ منهم قبل التسلسل بأرقامٍ عشوائيّةٍ في المدى نفسِه. فحين
	// يبلغ التسلسلُ منطقةً مأهولةً **يتصادم — ويسقط اختبارٌ بريء.**
	//
	// **فيُقفَز فوق المشغول**: التصادمُ يُدفع بالتقدّم لا بالفشل.
	if _, err := pool.Exec(ctx,
		`CREATE SEQUENCE IF NOT EXISTS test_phone_seq START 1`); err != nil {
		t.Fatalf("تعذّر تهيئةُ تسلسل الأرقام: %v", err)
	}
	var id string
	var err error
	for attempt := 0; attempt < 50; attempt++ {
		err = pool.QueryRow(ctx, `
			INSERT INTO users (phone, full_name)
			VALUES ('+9639' || lpad((nextval('test_phone_seq') % 100000000)::text, 8, '0'), $1)
			RETURNING id`, "اختبار "+role).Scan(&id)
		if err == nil {
			break
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
			break
		}
	}
	if err != nil {
		t.Fatalf("تعذّر إنشاء مستخدم: %v", err)
	}
	if role != "" {
		if _, err := pool.Exec(ctx,
			`INSERT INTO user_roles (user_id, role_code) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			id, role); err != nil {
			t.Fatalf("تعذّر منح الدور: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id)
	})
	return id
}
