package qa

// ══════════════════════════════════════════════════════════════════════
// **الدوام ما بيتسكّر قبل نهاية دوام المنصّة** — قرارُ المالك ٢٠٢٦-١٢-٠١
// ══════════════════════════════════════════════════════════════════════

import (
	"net/http"
	"testing"
	"time"

	"github.com/servacode/rahalgo/backend/internal/platform"
	"github.com/servacode/rahalgo/backend/internal/shifts"
)

// shiftLockOpenNow **المنصّة مفتوحة هلّق لساعتين بجدولٍ سارٍ** — حول ساعة دمشق الحاليّة.
func shiftLockOpenNow(t *testing.T, h *Harness) {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Damascus")
	if err != nil {
		t.Skip("لا منطقة زمنيّة")
	}
	now := time.Now().In(loc)
	m := now.Hour()*60 + now.Minute()
	if m < 5 || m > 23*60+30 {
		t.Skip("قريب من نصّ الليل — الفترة ما بتنكتب بيوم واحد")
	}
	start, end := m-60, m+120
	if start < 0 {
		start = 0
	}
	if end > 23*60+59 {
		end = 23*60 + 59
	}
	setHours(t, h, platform.Window{Day: int(now.Weekday()), Start: platform.Minutes(start), End: platform.Minutes(end)})
	t.Cleanup(func() { _, _ = h.Pool.Exec(ctxBG(), `DELETE FROM platform_hours`) })
	h.Setting("hours.platform_enforced", "true")
	h.Setting("hours.platform_switch", `"schedule"`)
}

func shiftLockOnShift(t *testing.T, h *Harness, driverID string) {
	t.Helper()
	if _, err := shifts.Open(ctxBG(), h.Pool, driverID, 0, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = shifts.Close(ctxBG(), h.Pool, driverID, shifts.ReasonQA) })
}

func shiftLockOn(t *testing.T, h *Harness, driverID string) bool {
	t.Helper()
	var on bool
	if err := h.Pool.QueryRow(ctxBG(), `SELECT on_shift FROM users WHERE id = $1`, driverID).Scan(&on); err != nil {
		t.Fatal(err)
	}
	return on
}

// TestSHIFTLOCK01_NoCloseNoLogoutThenRequestApproved **بوقت الدوام**: لا سكّر ولا خروج يسكّر · طلبٌ
// بسبب، واحدٌ معلّق · الإدارة بتقبل فيتسكّر الدوام · و`/driver/me` بيعرف القفل.
//
// **وعلى الشيفرة القديمة يسقط**: السكّر بيمشي.
func TestSHIFTLOCK01_NoCloseNoLogoutThenRequestApproved(t *testing.T) {
	h := New(t)
	shiftLockOpenNow(t, h)
	drv := h.NewUser("driver")
	shiftLockOnShift(t, h, drv.ID)

	for _, via := range []string{"", "logout"} {
		r := h.POST("/api/v1/driver/shift", drv.Token, map[string]any{"on": false, "via": via})
		if r.Code != http.StatusConflict || r.Err() != "shift_locked" {
			t.Fatalf("**السكّر مشي بوقت الدوام** (via=%q): %d %s", via, r.Code, r.Body)
		}
	}
	if !shiftLockOn(t, h, drv.ID) {
		t.Fatal("**الدوام تسكّر**")
	}
	me := h.GET("/api/v1/driver/me", drv.Token).JSON()
	if me["shift_locked_until"] == nil {
		t.Fatalf("**الشاشة ما بتعرف القفل**: %v", me["shift_locked_until"])
	}

	if r := h.POST("/api/v1/driver/shift/close-request", drv.Token, map[string]any{"reason": "x"}); r.Err() != "shift_close_reason" {
		t.Fatalf("**سببٌ قصير انقبل**: %s", r.Body)
	}
	r := h.POST("/api/v1/driver/shift/close-request", drv.Token, map[string]any{"reason": "عطل بالموتور"})
	if r.Code != http.StatusOK {
		t.Fatalf("الطلب: %s", r)
	}
	_ = h.POST("/api/v1/driver/shift/close-request", drv.Token, map[string]any{"reason": "مرّة تانية"})
	var pending int
	if err := h.Pool.QueryRow(ctxBG(), `SELECT count(*) FROM driver_shift_close_requests
		WHERE driver_id = $1 AND status = 'pending'`, drv.ID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("**طلبات معلّقة**: %d", pending)
	}

	ops := h.NewUser("operations")
	list := h.GET("/api/v1/admin/shift-close-requests", ops.Token)
	if list.Code != http.StatusOK {
		t.Fatalf("**العمليات ما بتشوف الطلبات**: %s", list)
	}
	reqs, _ := list.JSON()["requests"].([]any)
	var id string
	for _, it := range reqs {
		m, _ := it.(map[string]any)
		if m["driver_id"] == drv.ID {
			id, _ = m["id"].(string)
			if m["reason"] != "عطل بالموتور" {
				t.Fatalf("**السبب**: %v", m["reason"])
			}
		}
	}
	if id == "" {
		t.Fatalf("**الطلب مو بالقائمة**: %v", reqs)
	}

	admin := h.NewUser("admin")
	if r := h.POST("/api/v1/admin/shift-close-requests/"+id+"/approve", admin.Token, map[string]any{}); r.Code != http.StatusOK {
		t.Fatalf("القبول: %s", r)
	}
	if shiftLockOn(t, h, drv.ID) {
		t.Fatal("**القبول ما سكّر الدوام**")
	}
	if r := h.POST("/api/v1/admin/shift-close-requests/"+id+"/approve", admin.Token, map[string]any{}); r.Code != http.StatusNotFound {
		t.Fatalf("**قبولٌ مرّتين**: %d", r.Code)
	}
}

// TestSHIFTLOCK02_RejectKeepsShiftAndNoLockWithoutSchedule **الرفض بيخلّي الدوام مفتوح** · وبلا جدولٍ
// سارٍ السكّر بيمشي متل قبل.
func TestSHIFTLOCK02_RejectKeepsShiftAndNoLockWithoutSchedule(t *testing.T) {
	h := New(t)
	shiftLockOpenNow(t, h)
	drv := h.NewUser("driver")
	shiftLockOnShift(t, h, drv.ID)
	r := h.POST("/api/v1/driver/shift/close-request", drv.Token, map[string]any{"reason": "مريض"})
	if r.Code != http.StatusOK {
		t.Fatalf("الطلب: %s", r)
	}
	q, _ := r.JSON()["request"].(map[string]any)
	id, _ := q["id"].(string)
	admin := h.NewUser("admin")
	if r := h.POST("/api/v1/admin/shift-close-requests/"+id+"/reject", admin.Token, map[string]any{"note": "كمّل لآخر الدوام"}); r.Code != http.StatusOK {
		t.Fatalf("الرفض: %s", r)
	}
	if !shiftLockOn(t, h, drv.ID) {
		t.Fatal("**الرفض سكّر الدوام**")
	}

	h.Setting("hours.platform_enforced", "false")
	if r := h.POST("/api/v1/driver/shift", drv.Token, map[string]any{"on": false}); r.Code != http.StatusOK {
		t.Fatalf("**بلا جدول السكّر لازم يمشي**: %s", r)
	}
}
