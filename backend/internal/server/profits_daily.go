package server

/*
«اليوميّة» — تبويبٌ في صفحة الأرباح (قرارُ المالك ٢٠٢٦-١٢-٠٩): سطرٌ لكلّ يوم حساب
(٩ الصبح ← ٩ الصبح بدمشق، `platform.day_start_hour`) فيه نصيبُ المنصّة من أجور التوصيل
وعمولاتُ المتاجر مع هامش الأصناف، ومجموعُهما، ثمّ سطرُ «المجموع» للمدّة كلّها.

**قراءةٌ فقط** — لا قيدَ ولا حركةَ مال.

**والأرقامُ من حساب الكشف نفسِه لا من حسابٍ ثانٍ** (`platformProfit`):

  - الطلبُ يدخل يومَ آخرِ قيد ربحٍ له في الخزينة (`treasuryEntriesCTE`، باب `order`) —
    فطلبٌ سُلّم الساعة ٣ فجراً يقع في يوم الحساب السابق، كما في الكشف.
  - حصّةُ التوصيل = `delivery_fee + promo_delivery_waived − driver_fee` (سطر `delivery_share`).
  - العمولةُ = `platform_commission` + هامشُ الأصناف (`orders.OrderMarginSQL`) + خصمُ الصنف على
    حساب المنصّة (سطر `commission` = `Commission + Margin`).

فمجموعُ المدّة هنا يساوي سطرَي «عمولة المنصّة» و«حصّة التوصيل» في كشف المدّة نفسِها
بالضبط — والفحصُ `PDAY02` يثبته.

**والأيّامُ الصفريّة تظهر** حين تكون المدّةُ محدودةً من الطرفين (أو من أوّلها حتّى اليوم)
وأقصرَ من ٤٠٠ يوم — فيرى المالكُ اليومَ الذي لم يربح فيه. **و«من أوّل يوم» تُظهر الأيّامَ
التي فيها حركة وحدَها** — وإلّا امتلأت الشاشةُ بأصفارٍ من قبل الإطلاق.
*/

import (
	"context"
	"net/http"
	"time"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/orders"
)

// profitDayMaxFill أطولُ مدّةٍ تُملأ أيّامُها الصفريّة.
const profitDayMaxFill = 400

// profitDay سطرُ يومٍ في «اليوميّة».
type profitDay struct {
	Day           string `json:"day"`
	Orders        int    `json:"orders"`
	DeliveryShare int64  `json:"delivery_share"`
	Commission    int64  `json:"commission"`
	Total         int64  `json:"total"`
}

// platformProfitDays **أرقامُ الكشف يوماً يوماً** — الأحدثُ أوّلاً، والأيّامُ التي فيها حركة وحدَها.
func (s *Server) platformProfitDays(ctx context.Context, from, to string) ([]profitDay, error) {
	rows, err := s.pg.Query(ctx, treasuryEntriesCTE+`,
		od AS (
			-- **يومُ الطلب يومُ آخر قيد ربحٍ له** — وهو نفسُه لكلّ قيوده (at مشترك).
			SELECT order_id, account_day(max(at)) AS d FROM inr WHERE bucket = 'order' GROUP BY order_id
		)
		SELECT od.d::text, count(*),
		       COALESCE(sum(o.delivery_fee + o.promo_delivery_waived - o.driver_fee), 0),
		       COALESCE(sum(o.platform_commission + `+orders.OrderMarginSQL("o.id")+` + it.platform_cut), 0)
		FROM od
		JOIN orders o ON o.id = od.order_id
		LEFT JOIN LATERAL (
			SELECT COALESCE(sum(oi.offer_cut * oi.qty) FILTER (WHERE oi.offer_borne_by = 'platform'), 0) AS platform_cut
			  FROM order_items oi WHERE oi.order_id = o.id) it ON true
		GROUP BY od.d
		ORDER BY od.d DESC`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []profitDay{}
	for rows.Next() {
		var d profitDay
		if err := rows.Scan(&d.Day, &d.Orders, &d.DeliveryShare, &d.Commission); err != nil {
			return nil, err
		}
		d.Total = d.DeliveryShare + d.Commission
		out = append(out, d)
	}
	return out, rows.Err()
}

// fillProfitDays **يملأ الأيّامَ الصفريّة** بين from وto (والفارغُ «اليوم»)، الأحدثُ أوّلاً.
// ويردّ الأيّامَ كما هي إن لم يكن للمدّة أوّل أو طالت أكثر من profitDayMaxFill.
func fillProfitDays(days []profitDay, from, to, today string) ([]profitDay, bool) {
	if from == "" {
		return days, false
	}
	end := to
	if end == "" || end > today {
		end = today
	}
	fd, err1 := time.Parse("2006-01-02", from)
	ed, err2 := time.Parse("2006-01-02", end)
	if err1 != nil || err2 != nil || ed.Before(fd) || int(ed.Sub(fd).Hours()/24) >= profitDayMaxFill {
		return days, false
	}
	have := make(map[string]profitDay, len(days))
	for _, d := range days {
		have[d.Day] = d
	}
	out := make([]profitDay, 0, int(ed.Sub(fd).Hours()/24)+1)
	for d := ed; !d.Before(fd); d = d.AddDate(0, 0, -1) {
		k := d.Format("2006-01-02")
		if x, ok := have[k]; ok {
			out = append(out, x)
			delete(have, k)
		} else {
			out = append(out, profitDay{Day: k})
		}
	}
	// يومٌ فيه حركةٌ بعد «اليوم» (ساعةٌ منحرفة) لا يضيع.
	ahead := []profitDay{}
	for _, x := range days {
		if _, left := have[x.Day]; left {
			ahead = append(ahead, x)
		}
	}
	return append(ahead, out...), true
}

// handleProfitsDaily GET /admin/profits/daily?from=&to= — «اليوميّة».
func (s *Server) handleProfitsDaily(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, to := q.Get("from"), q.Get("to")
	if err := profitRangeOK(from, to); err != nil {
		s.respondErr(w, err)
		return
	}
	days, err := s.platformProfitDays(r.Context(), from, to)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	total := profitDay{Day: ""}
	for _, d := range days {
		total.Orders += d.Orders
		total.DeliveryShare += d.DeliveryShare
		total.Commission += d.Commission
		total.Total += d.Total
	}
	today := s.accountToday(r.Context()).Format("2006-01-02")
	days, filled := fillProfitDays(days, from, to, today)
	httpx.JSON(w, http.StatusOK, map[string]any{
		"basis":          "ledger_entry_damascus",
		"days":           days,
		"total":          total,
		"zero_days":      filled,
		"today":          today,
		"day_start_hour": s.dayStartHour(r.Context()),
	})
}
