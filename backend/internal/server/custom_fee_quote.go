package server

import (
	"net/http"
	"strconv"

	"github.com/servacode/rahalgo/backend/internal/httpx"
)

// handlePublicCustomFee `GET /public/custom-fee?lat=&lng=&mode=purchase|amanah` — **أجرةُ الطلب الخاصّ
// قبل الطلب لنقطة التسليم** (٢٠٢٦-١٢-٠٧) بحسبة الإنشاء نفسِها. **ومنذ ٢٠٢٦-١٢-١١ هي أجرةُ المنطقة
// لكلّ الأنواع** (`orders.ZoneFeeAt`): أجرةُ منطقة النقطة أو الافتراضيّةُ الواحدة، والمشترياتُ والأمانةُ
// سواء، والمنصّةُ تحدّدها دائماً. **وبلا نقطةٍ الافتراضيّة.** والشكلُ كما كان (`source`, `admin_defined`,
// `fee`, `zone`) — التطبيقاتُ القديمةُ تقرؤه. **وعرضٌ لا حكم** — اللقطةُ عند الإنشاء.
func (s *Server) handlePublicCustomFee(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	fee := s.orders.DefaultFee(ctx, s.pg)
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
			fee, zone = zf, true
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"source": "admin_defined", "admin_defined": true, "fee": fee, "zone": zone,
	})
}
