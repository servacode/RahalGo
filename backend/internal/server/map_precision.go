package server

// ══════════════════════════════════════════════════════════════════════
// **دقّةُ الخريطة** (قرارُ المالك ٢٠٢٦-١٢-٠٢، هجرة ٠٥٧٦) — انظر `orders/map_precision.go`
// ══════════════════════════════════════════════════════════════════════
//
//	GET /admin/ops-map/doors?min_lat&min_lng&max_lat&max_lng   المداخلُ المحفوظة ونقاطُ الوقوف المتعلَّمة
//
// وتُلحَق `map_precision` بطلباتِ الكابتن (`/driver/orders`) وبملفّ الطلب للمكتب.

import (
	"context"
	"net/http"
	"strconv"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/orders"
)

// mapPrecisionRule **حدودُ الحكم من اللوحة.**
func (s *Server) mapPrecisionRule(ctx context.Context) orders.MapPrecisionRule {
	return orders.MapPrecisionRule{
		DoubtfulScore:    s.liveSetting(ctx, orders.SettingDoubtfulPinScore),
		PanelM:           s.liveSetting(ctx, orders.SettingLastMetersPanelM),
		LiveMaxAccuracyM: s.liveSetting(ctx, orders.SettingLiveMaxAccuracyM),
	}
}

// attachDriverMapPrecision **يُلحق دقّةَ الخريطة بطلبات السائق** — **وتعثّرُه لا يُسقط القائمة.**
func (s *Server) attachDriverMapPrecision(ctx context.Context, driverID string, list []driverOrder) {
	ids := make([]string, 0, len(list))
	for i := range list {
		if list[i].ReturnTo == "" {
			ids = append(ids, list[i].ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	got, err := s.orders.MapPrecisionFor(ctx, ids, driverID, s.mapPrecisionRule(ctx))
	if err != nil {
		s.logger.Warn("دقّةُ الخريطة: تعذّرت القراءة", "driver", driverID, "error", err)
		return
	}
	for i := range list {
		if p, ok := got[list[i].ID]; ok && list[i].ReturnTo == "" {
			list[i].MapPrecision = p
		}
	}
}

// opsDoorMaxRows **سقفُ ما تردّه طبقةُ المداخل** — الصندوقُ الظاهرُ على الخريطة وحدَه.
const opsDoorMaxRows = 2000

// handleOpsDoors **المداخلُ المحفوظة ونقاطُ الوقوف المتعلَّمة ضمن صندوق الخريطة** — لطبقتَي الخريطة.
// `kind`: `saved` أو `learned`. **والمتعلَّمةُ عناقيدُ ≥ ٢** كما يحكم `order_door`، لا نقاطٌ مفردة.
func (s *Server) handleOpsDoors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var box [4]float64
	for i, k := range []string{"min_lat", "min_lng", "max_lat", "max_lng"} {
		v, err := strconv.ParseFloat(q.Get(k), 64)
		if err != nil || v < -180 || v > 180 {
			s.respondErr(w, errValidation)
			return
		}
		box[i] = v
	}
	rows, err := s.pg.Query(r.Context(), `
		SELECT 'saved', ST_Y(a.entrance::geometry), ST_X(a.entrance::geometry), 1,
		       ST_Distance(a.entrance, a.location)::float8
		  FROM user_addresses a
		 WHERE a.entrance IS NOT NULL
		   AND a.entrance::geometry && ST_MakeEnvelope($2, $1, $4, $3, 4326)
		UNION ALL
		SELECT 'learned', ST_Y(g.pt::geometry), ST_X(g.pt::geometry), g.n, g.gap
		  FROM (
		    SELECT ST_SetSRID(ST_MakePoint(avg(ST_X(b.point::geometry)), avg(ST_Y(b.point::geometry))), 4326)::geography AS pt,
		           count(*)::int AS n, min(ST_Distance(a.pin, b.point))::float8 AS gap
		      FROM delivery_stop_points a
		      JOIN orders oa ON oa.id = a.order_id AND oa.status = 'delivered'
		      JOIN delivery_stop_points b ON b.stop_key = a.stop_key AND ST_DWithin(a.point, b.point, 30)
		      JOIN orders ob ON ob.id = b.order_id AND ob.status = 'delivered'
		     WHERE a.point::geometry && ST_MakeEnvelope($2, $1, $4, $3, 4326)
		       AND a.created_at > now() - interval '365 days' AND b.created_at > now() - interval '365 days'
		     GROUP BY a.id
		    HAVING count(*) >= 2
		  ) g
		 LIMIT $5`, box[0], box[1], box[2], box[3], opsDoorMaxRows)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer rows.Close()
	type door struct {
		Kind string  `json:"kind"`
		Lat  float64 `json:"lat"`
		Lng  float64 `json:"lng"`
		N    int     `json:"n"`
		GapM float64 `json:"gap_m"`
	}
	out := []door{}
	for rows.Next() {
		var d door
		if err := rows.Scan(&d.Kind, &d.Lat, &d.Lng, &d.N, &d.GapM); err != nil {
			s.respondErr(w, err)
			return
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"doors": out})
}

// attachAdminMapPrecision **يُلحق دقّةَ الخريطة بطلباتٍ جاريةٍ للمكتب** — **وتعثّرُه لا يُسقط القائمة.**
// (`list` شريحةٌ تُعدَّل عناصرُها في مكانها.)
func (s *Server) attachAdminMapPrecision(ctx context.Context, list []orders.Order) {
	ids := make([]string, 0, len(list))
	for i := range list {
		if list[i].ClosedAt == nil {
			ids = append(ids, list[i].ID)
		}
	}
	if len(ids) == 0 {
		return
	}
	got, err := s.orders.MapPrecisionFor(ctx, ids, "", s.mapPrecisionRule(ctx))
	if err != nil {
		s.logger.Warn("دقّةُ الخريطة: تعذّرت القراءة للمكتب", "error", err)
		return
	}
	for i := range list {
		if p, ok := got[list[i].ID]; ok {
			list[i].MapPrecision = p
		}
	}
}
