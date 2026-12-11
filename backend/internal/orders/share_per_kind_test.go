package orders_test

// ══════════════════════════════════════════════════════════════════════
// **حصّةُ المنصّة — كانت لكلّ نوعٍ وحدَه (٢٠٢٦-١٠-١٣)، وصارت نسبةً واحدة (٢٠٢٦-١٢-١١)**
// ══════════════════════════════════════════════════════════════════════
//
// «مثلاً ١٥٠ بحيث الـ١٠٠ للسائق والـ٥٠ للمنصّة… إذا ٠ معناها كلّها للسائق».

import (
	"context"
	"testing"

	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/testdb"
)

func setShare(t *testing.T, value string) {
	t.Helper()
	pool := testdb.Pool(t)
	ctx := context.Background()
	var prev *string
	_ = pool.QueryRow(ctx, `SELECT value::text FROM app_settings WHERE key = 'delivery.share_all'`).Scan(&prev)
	if _, err := pool.Exec(ctx, `INSERT INTO app_settings (key, value) VALUES ('delivery.share_all', $1::jsonb)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if prev != nil {
			_, _ = pool.Exec(context.Background(), `UPDATE app_settings SET value = $1::jsonb WHERE key = 'delivery.share_all'`, *prev)
		}
	})
}

// TestShare_AmanahFixedFiftyOfOneFifty **أمانةٌ ١٥٠٠ وحصّةٌ ٢٠٪ ⇒ للسائق ١٢٠٠ وللمنصّة ٣٠٠** —
// **والمشترياتُ بالنسبة نفسِها** (حصّةٌ واحدةٌ لكلّ الأنواع منذ ٢٠٢٦-١٢-١١؛ كانت لكلّ نوعٍ حصّتُه مبلغاً أو نسبة).
func TestShare_AmanahFixedFiftyOfOneFifty(t *testing.T) {
	svc, w, customer, driver, _ := cqSetup(t)
	ctx := context.Background()
	cqArmTreasury(t)
	setShare(t, "20")

	amanah := cqSeedOrder(t, w, customer, driver, "driver_defined", nil, true)
	setMode(t, amanah, orders.CustomModeAmanah)
	if err := svc.AgreeCustomStep(ctx, amanah, driver, orders.AgreeStepFee, 0, 1500); err != nil {
		t.Fatalf("أجرةُ الأمانة: %v", err)
	}
	if _, err := svc.ConfirmQuote(ctx, amanah, customer, "cash", 1500, 1); err != nil {
		t.Fatalf("الموافقة: %v", err)
	}
	for _, to := range []string{"picked_up", "on_the_way", "at_dropoff", "delivered"} {
		if _, err := svc.Transition(ctx, driver, []string{"driver"}, amanah, to, ""); err != nil {
			t.Fatalf("الانتقال إلى %s: %v", to, err)
		}
	}
	var drv, pct int64
	if err := testdb.Pool(t).QueryRow(ctx, `SELECT driver_fee, snap_platform_delivery_percent FROM orders WHERE id = $1`,
		amanah).Scan(&drv, &pct); err != nil {
		t.Fatal(err)
	}
	if drv != 1200 || pct != 20 {
		t.Fatalf("أجرُ السائق %d واللقطة %d — والمنتظَرُ ١٢٠٠ و٢٠", drv, pct)
	}
	if b, _ := w.Balance(ctx, driver); b != 1200 {
		t.Fatalf("محفظةُ السائق=%d — المنتظَر 1200", b)
	}
	if got := cqTreasury(t); got != 300 {
		t.Fatalf("نصيبُ المنصّة=%d — المنتظَر 300", got)
	}

	// **والمشترياتُ بالحصّة نفسِها.**
	purchase := cqSeedOrder(t, w, customer, driver, "driver_defined", nil, true)
	if err := svc.AgreeCustomStep(ctx, purchase, driver, orders.AgreeStepFee, 0, 1500); err != nil {
		t.Fatalf("أجرةُ المشتريات: %v", err)
	}
	if err := testdb.Pool(t).QueryRow(ctx, `SELECT driver_fee FROM orders WHERE id = $1`, purchase).Scan(&drv); err != nil {
		t.Fatal(err)
	}
	if drv != 1200 {
		t.Fatalf("أجرُ سائق المشتريات %d — والمنتظَرُ ١٢٠٠", drv)
	}
}
