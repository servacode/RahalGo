package server

// ══════════════════════════════════════════════════════════════════════
// **موقع الطرفين المباشر من الواتساب** (قرار المالك ٢٠٢٦-١٢-٠١)
// ══════════════════════════════════════════════════════════════════════
//
// «الافضل المستلم والمسلم هيك اقوى لان نقدر نصل للشخصين بدقة عالية». مستلم توصيلة المتجر،
// ومستلم طلب الواتساب، وطرفا الأمانة: أول نقطة بتملا طلب الموقع (`HandleWALocationKind`) متل قبل،
// **والتحديثات اللي بتجي بعدها من المشاركة المباشرة ما عادت تنرمى**:
//
//	طرف التسليم  ← موقع مباشر للطلب (`SaveWAPartyLive`) — الكابتن بيشوفه متل زبون التطبيق.
//	طرف الاستلام ← نقطة الاستلام بتتحرّك (`MovePartyPickup`) لحد ما يستلم الكابتن، كل ٢٠ ثانية بالأكثر.
//
// **ورسالة وحدة لكل طرف** (`SweepWAPartyLiveNudge`): إذا ما في موقع مباشر حيّ —
//
//	طرف التسليم  ← بعد ما يستلم الكابتن الغرض بدقيقة.
//	طرف الاستلام ← بعد ما ينقبل الطلب عند كابتن بدقيقة.
//
// والمفتاح `orders.live_nudge_enabled` بيطفيها مع تذكير التطبيق.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/orders"
)

// waPartyLiveReply **ردٌّ مرّة وحدة للطلب** — التحديثات بتوصل كل شوي وما منردّ على كل وحدة.
const waPartyLiveReply = "وصلنا موقعك المباشر ✅ الكابتن شايفو هلق."

// waPartyLive **تحديثُ موقعٍ مباشرٍ من طرفٍ موقعُه وصل قبل** — ويردّ نصّ الردّ (فاضي = لا ردّ)
// وهل كان إلو طلب. **والموقعُ الثابت ما بيحرّك شي** — المشاركة المباشرة وحدها.
func (s *Server) waPartyLive(ctx context.Context, phone string, lat, lng, accuracy float64, live bool) (string, bool) {
	if !live {
		return "", false
	}
	var reqID, orderID, role string
	err := s.pg.QueryRow(ctx, `
		SELECT l.id::text, o.id::text, r.role
		  FROM recipient_location_requests l
		  JOIN orders o ON o.id = l.order_id
		  CROSS JOIN LATERAL (SELECT `+partyRoleSQL+` AS role) r
		 WHERE l.phone = $1 AND l.received_at IS NOT NULL AND l.expires_at > now()
		   AND `+partyOpenSQL+`
		 ORDER BY l.received_at DESC LIMIT 1`, phone).Scan(&reqID, &orderID, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false
	}
	if err != nil {
		s.logger.Warn("موقع الطرف من الواتساب: القراءة سقطت", "error", err)
		return "", false
	}
	acc := locReqAcc(&accuracy)
	switch role {
	case orders.PartyDropoff:
		driverID, err := s.orders.SaveWAPartyLive(ctx, orderID, lat, lng, acc)
		if err != nil {
			if !errors.Is(err, orders.ErrLiveInactive) {
				s.logger.Warn("موقع الطرف من الواتساب: الحفظ سقط", "order", orderID, "error", err)
			}
			return "", true
		}
		s.notifyCustomerLive(driverID, orderID)
		s.publishCustomerLiveToOps(orderID, &lat, &lng, acc)
	default:
		tag, err := s.pg.Exec(ctx, `
			UPDATE recipient_location_requests SET party_live_at = now()
			 WHERE id = $1 AND (party_live_at IS NULL OR party_live_at < now() - make_interval(secs => $2))`,
			reqID, int(partyPickupEvery.Seconds()))
		if err != nil {
			s.logger.Warn("موقع الطرف من الواتساب: التخفيف سقط", "order", orderID, "error", err)
			return "", true
		}
		if tag.RowsAffected() == 1 {
			moved, err := s.orders.MovePartyPickup(ctx, orderID, role, lat, lng)
			if err != nil {
				s.logger.Warn("موقع الطرف من الواتساب: نقطة الاستلام سقطت", "order", orderID, "error", err)
				return "", true
			}
			if moved {
				s.touch("orders", "ops")
			}
		}
	}
	if s.rdb != nil {
		first, err := s.rdb.SetNX(ctx, "walive:party:"+orderID+":"+role, "1", 6*time.Hour).Result()
		if err == nil && !first {
			return "", true
		}
	}
	return waPartyLiveReply, true
}

// waPartyNudgeHowTo **كيف يشارك** — بلا رابط (قرار المالك ٢٠٢٦-١١-٠٦).
const waPartyNudgeHowTo = "شارك موقعك المباشر ليوصلك بالضبط: اضغط 📎 ← الموقع ← شارك الموقع المباشر"

// waPartyNudgeText **نصُّ التذكير باسم صاحب العلاقة** (قرارُ المالك ٢٠٢٦-١٢-٠١: «لازم يعرف مين الي بدو
// الموقع وليش») — المستلم بيعرف من مين الطلب أو الأمانة، والمسلّم بيعرف لمين.
//
//	dropoff  «لديك طلب من متجر فلان» · «لديك أمانة من فلان» — والكابتن استلم وجاي.
//	pickup   «الكابتن جاي ياخد الأمانة لـ فلان» · fetch «ياخد طلب متجر فلان».
func waPartyNudgeText(role string, amanah bool, name string) string {
	name = strings.TrimSpace(name)
	what := "طلب"
	if amanah {
		what = "أمانة"
	}
	var line string
	if role == orders.PartyDropoff {
		line = "لديك " + what
		if name != "" {
			line += " من " + name
		}
		line += " عن طريق تطبيق رحّال غو 🚗 الكابتن استلم"
		if amanah {
			line += "ها"
		} else {
			line += "ه"
		}
		line += " وجاي لعندك."
	} else {
		line = "الكابتن جاي لعندك من تطبيق رحّال غو ياخد ال" + what
		if name != "" {
			line += " لـ " + name
		}
		line += " 🚗"
	}
	return line + "\n" + waPartyNudgeHowTo
}

// waPartyNudgeAfter **كم منستنّى بعد الاستلام أو القبول** قبل التذكير.
const waPartyNudgeAfter = time.Minute

// SweepWAPartyLiveNudge **جولةٌ واحدة** — ويردّ عددَ الرسائل اللي وصلت. **الحجزُ قبل الإرسال**
// (`live_nudge_at`) فما بتنبعت مرّتين، ورسالةٌ ما وصلت ما بتنعاد.
func (s *Server) SweepWAPartyLiveNudge(ctx context.Context) int {
	if !s.settings.GetBool(ctx, "orders.live_nudge_enabled") || !s.merchantReady() {
		return 0
	}
	rows, err := s.pg.Query(ctx, `
		SELECT l.id::text, l.phone, r.role,
		       o.wa_amanah OR (o.kind = 'custom' AND o.custom_mode = 'amanah'),
		       CASE WHEN r.role = 'dropoff' THEN
		            CASE WHEN o.kind = 'custom' AND o.custom_mode = 'amanah' AND o.amanah_direction = 'send'
		                      THEN COALESCE(cu.full_name, '')
		                 WHEN o.wa_amanah OR (o.kind = 'custom' AND o.custom_mode = 'amanah')
		                      THEN COALESCE(NULLIF(o.amanah_holder_name, ''), NULLIF(o.pickup_name, ''), '')
		                 ELSE COALESCE(NULLIF(m.name, ''), NULLIF(o.pickup_name, ''), NULLIF(l.store_label, ''), '') END
		       ELSE
		            CASE WHEN o.kind = 'merchant_delivery' THEN COALESCE(m.name, '')
		                 ELSE COALESCE(NULLIF(o.recipient_name, ''), NULLIF(cu.full_name, ''), '') END
		       END
		  FROM recipient_location_requests l
		  JOIN orders o ON o.id = l.order_id
		  LEFT JOIN users cu ON cu.id = o.customer_id
		  LEFT JOIN merchants m ON m.id = o.merchant_id
		  CROSS JOIN LATERAL (SELECT `+partyRoleSQL+` AS role) r
		 WHERE l.live_nudge_at IS NULL AND l.expires_at > now()
		   AND l.created_at > now() - interval '1 day'
		   AND o.driver_id IS NOT NULL AND `+partyOpenSQL+`
		   AND CASE WHEN r.role = 'dropoff' THEN
		            o.status IN ('picked_up', 'on_the_way', 'at_dropoff')
		        AND (SELECT max(e.created_at) FROM order_events e
		              WHERE e.order_id = o.id AND e.to_status = 'picked_up') < now() - make_interval(secs => $1)
		        AND NOT EXISTS (SELECT 1 FROM order_live_locations ll
		                         WHERE ll.order_id = o.id AND ll.at > now() - interval '2 minutes')
		       ELSE
		            o.status IN ('assigned', 'at_pickup')
		        AND (SELECT max(e.created_at) FROM order_events e
		              WHERE e.order_id = o.id AND e.to_status = 'assigned') < now() - make_interval(secs => $1)
		        AND (l.party_live_at IS NULL OR l.party_live_at < now() - interval '2 minutes')
		       END
		 ORDER BY l.created_at
		 LIMIT $2`, int(waPartyNudgeAfter.Seconds()), waLocFollowUpBatch)
	if err != nil {
		s.logger.Warn("تذكير موقع الطرف: القراءة سقطت", "error", err)
		return 0
	}
	type cand struct {
		id, phone, role, name string
		amanah                bool
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.phone, &c.role, &c.amanah, &c.name); err != nil {
			rows.Close()
			s.logger.Warn("تذكير موقع الطرف: القراءة سقطت", "error", err)
			return 0
		}
		cands = append(cands, c)
	}
	rows.Close()
	sent := 0
	for _, c := range cands {
		if ctx.Err() != nil {
			break
		}
		tag, err := s.pg.Exec(ctx, `
			UPDATE recipient_location_requests SET live_nudge_at = now()
			 WHERE id = $1 AND live_nudge_at IS NULL`, c.id)
		if err != nil || tag.RowsAffected() == 0 {
			continue
		}
		text := waPartyNudgeText(c.role, c.amanah, c.name)
		sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		ok := s.sendText(sendCtx, c.phone, text)
		cancel()
		if ok {
			sent++
		}
	}
	return sent
}
