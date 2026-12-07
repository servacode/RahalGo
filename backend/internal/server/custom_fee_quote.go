package server

import (
	"net/http"
	"strconv"

	"github.com/servacode/rahalgo/backend/internal/httpx"
)

// handlePublicCustomFee `GET /public/custom-fee?lat=&lng=&mode=purchase|amanah` — **أجرةُ الطلب الخاصّ
// قبل الطلب لنقطة التسليم** (٢٠٢٦-١٢-٠٧). كانت الشاشةُ تقرأ الإعدادَ العامّ (`custom_delivery`) وحدَه،
// **ومفتاحُ أجرة المنطقة مشتعلٌ ⇒ يُعرض رقمٌ غيرُ الذي يُلقَط عند الإنشاء.** فالجوابُ هنا بحسبة الإنشاء
// نفسِها: أجرةُ المنطقة إن وجبت، وإلّا سياسةُ الإعدادات كما كانت. **وعرضٌ لا حكم** — اللقطةُ عند الإنشاء.
func (s *Server) handlePublicCustomFee(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	source := s.settings.GetString(ctx, "delivery.custom_fee_source")
	fee := s.settings.GetInt(ctx, "delivery.custom_fee")
	amanah := s.settings.GetInt(ctx, "delivery.custom_fee_amanah")
	if r.URL.Query().Get("mode") == "amanah" && amanah > 0 {
		fee = amanah
	}
	zone := false
	lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lng, err2 := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if err1 == nil && err2 == nil {
		zf, ok, err := s.orders.ZoneFeeAt(ctx, s.pg, lat, lng)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		if ok {
			source, fee, zone = "admin_defined", zf, true
		}
	}
	if source != "admin_defined" {
		fee = 0
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"source": source, "admin_defined": source == "admin_defined", "fee": fee, "zone": zone,
	})
}
