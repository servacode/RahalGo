-- ══════════════════════════════════════════════════════════════════════
-- دقّة الخريطة: نقطةُ الوقوف المتعلَّمة لكل عنوان (قرارُ المالك ٢٠٢٦-١٢-٠٢)
-- ══════════════════════════════════════════════════════════════════════
--
-- عند صورة التسليم نسجّل أين وقف الكابتن فعلاً (إحداثيات الصورة + الدقّة) إن كانت الدقّة جيّدة.
-- حين تتجمّع نقطتان أو أكثر لنفس العنوان ضمن ٣٠ م تصير «نقطةً متعلَّمة» يُقاد إليها الكابتن
-- كالمدخل المحفوظ تماماً — عبر حقلَي entrance_lat/entrance_lng نفسيهما، فلا يتغيّر شيء بالتطبيق القديم.
--
-- المفتاح (stop_key): 'a:<معرّف عنوان محفوظ>' إن وُجد عنوانٌ للزبون ضمن ٣٠ م من دبّوس الطلب،
-- وإلّا 'p:<أرقام الهاتف>' لزبون واتساب/هاتف بلا عنوان محفوظ (مع تقييد القرب من الدبّوس ٣٠ م).
-- لا تُحسب إلّا نقاط الطلبات التي انتهت «سُلّم» فعلاً (ضمّ مع orders).

CREATE TABLE IF NOT EXISTS delivery_stop_points (
    id         bigserial PRIMARY KEY,
    order_id   uuid NOT NULL UNIQUE REFERENCES orders(id) ON DELETE CASCADE,
    stop_key   text NOT NULL,
    address_id uuid REFERENCES user_addresses(id) ON DELETE SET NULL,
    pin        geography(Point, 4326) NOT NULL,
    point      geography(Point, 4326) NOT NULL,
    accuracy_m real NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS delivery_stop_points_key_idx ON delivery_stop_points (stop_key, created_at DESC);
CREATE INDEX IF NOT EXISTS delivery_stop_points_pin_idx ON delivery_stop_points USING gist (pin);

-- مفتاح العنوان: عنوانٌ محفوظٌ قريب، وإلّا الهاتف.
CREATE OR REPLACE FUNCTION stop_key_for(p_customer uuid, p_phone text, p_pin geography)
RETURNS text LANGUAGE plpgsql STABLE AS $$
DECLARE
    v_addr  uuid;
    v_phone text;
BEGIN
    IF p_pin IS NULL THEN RETURN NULL; END IF;
    IF p_customer IS NOT NULL THEN
        SELECT a.id INTO v_addr FROM user_addresses a
         WHERE a.user_id = p_customer AND ST_DWithin(a.location, p_pin, 30)
         ORDER BY ST_Distance(a.location, p_pin) LIMIT 1;
        IF v_addr IS NOT NULL THEN RETURN 'a:' || v_addr::text; END IF;
        SELECT u.phone::text INTO v_phone FROM users u WHERE u.id = p_customer;
    END IF;
    v_phone := regexp_replace(COALESCE(NULLIF(v_phone, ''), p_phone, ''), '\D', '', 'g');
    IF length(v_phone) >= 7 THEN RETURN 'p:' || v_phone; END IF;
    RETURN NULL;
END $$;

-- نقطةُ باب الطلب: المدخلُ المحفوظ أوّلاً (source='saved') ثمّ المتعلَّمة (source='learned', n = عدد النقاط
-- في العنقود). العنقود: أكبر مجموعة نقاط على ٣٠ م من بعضها (≥ ٢) خلال ٣٦٥ يوماً، والنقطة متوسّطها.
CREATE OR REPLACE FUNCTION order_door(p_customer uuid, p_phone text, p_dropoff geography)
RETURNS TABLE (point geography, source text, n int) LANGUAGE plpgsql STABLE AS $$
DECLARE
    v_pt  geography;
    v_key text;
BEGIN
    IF p_dropoff IS NULL THEN RETURN; END IF;
    IF p_customer IS NOT NULL THEN
        SELECT a.entrance INTO v_pt FROM user_addresses a
         WHERE a.user_id = p_customer AND a.entrance IS NOT NULL
           AND ST_DWithin(a.location, p_dropoff, 30)
         ORDER BY a.entrance_set_at DESC LIMIT 1;
        IF v_pt IS NOT NULL THEN
            RETURN QUERY SELECT v_pt, 'saved'::text, 1;
            RETURN;
        END IF;
    END IF;
    v_key := stop_key_for(p_customer, p_phone, p_dropoff);
    IF v_key IS NULL THEN RETURN; END IF;
    RETURN QUERY
    WITH c AS (
        SELECT sp.id, sp.point AS pt, sp.created_at
          FROM delivery_stop_points sp
          JOIN orders o ON o.id = sp.order_id AND o.status = 'delivered'
         WHERE sp.stop_key = v_key
           AND sp.created_at > now() - interval '365 days'
           AND ST_DWithin(sp.pin, p_dropoff, 30)
    ), seeds AS (
        SELECT a.id, a.created_at,
               count(*)::int AS cnt,
               avg(ST_X(b.pt::geometry)) AS ax, avg(ST_Y(b.pt::geometry)) AS ay
          FROM c a JOIN c b ON ST_DWithin(a.pt, b.pt, 30)
         GROUP BY a.id, a.created_at
    )
    SELECT ST_SetSRID(ST_MakePoint(s.ax, s.ay), 4326)::geography, 'learned'::text, s.cnt
      FROM seeds s WHERE s.cnt >= 2
     ORDER BY s.cnt DESC, s.created_at DESC LIMIT 1;
END $$;
