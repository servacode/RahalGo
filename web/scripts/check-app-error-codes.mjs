/**
 * ══════════════════════════════════════════════════════════════════════
 * **كلُّ رمزِ خطأٍ يصل التطبيقَ له عربيّة**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (شكوى المالك ٢٠٢٦-٠٨-١٨: «أرسل رمزاً لحذف حسابي لا يعمل».)
 *
 * # ما كان يقع
 *
 * **المحرّكُ يردّ سبباً صحيحاً** (`open_orders`: «لديك طلبٌ جارٍ»)،
 * **ولا ترجمةَ له في خريطة التطبيق** — فيسقط إلى عرض الرمز الخام،
 * **ويقرأ صاحبُه لاتينيّةً لا تعني له شيئا.**
 *
 * **وخمسةُ رموزٍ لحذف الحساب كانت كذلك**، ومثلُها `invalid_otp` قبلها.
 *
 * # ولماذا حارسٌ لا مراجعة
 *
 * **الرمزُ يُضاف في المحرّك ولا يُفتح ملفُّ أندرويد** — **ولا يظهر
 * العطبُ إلّا حين يقع الخطأُ عند مستعمِلٍ حقيقيّ**، وهو نادرٌ في
 * التجربة وكثيرٌ في الاستعمال.
 *
 * # وما لا يُحرَس
 *
 * **رموزٌ لا تبلغ التطبيقَ أصلاً** — أبوابُ الإدارة واللوحات. **وحارسٌ
 * يطلب ترجمةَ ما لا يُعرض يُملأ بنصوصٍ لا يقرؤها أحد**، فيُهمَل.
 */
import { readFileSync, readdirSync, statSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const here = dirname(fileURLToPath(import.meta.url));
const repo = join(here, "..", "..");

const map = readFileSync(
  join(repo, "mobile/ui/src/main/kotlin/com/rahalgo/ui/ApiErrors.kt"),
  "utf8",
);
/** **ما تعرفه الخريطة** — `"code" to R.string.x`. */
const known = new Set(
  [...map.matchAll(/"([a-z0-9_]+)" to R\.string\./g)].map((m) => m[1]),
);

/**
 * **الحزمُ التي تخدم التطبيقات** — أخطاؤها تصل شاشةَ هاتف.
 *
 * **و`server` تُستثنى**: فيها أبوابُ الإدارة واللوحات، **ورمزٌ لا يبلغ
 * هاتفاً لا يُطلب له نصٌّ في أندرويد.**
 */
const PACKAGES = ["identity", "orders", "wallet", "catalog", "cashbox"];

/**
 * ══════════════════════════════════════════════════════════════════════
 * **و`server` ليست كلُّها إدارة** — XG-45
 * ══════════════════════════════════════════════════════════════════════
 *
 * **كان استثناؤها كاملاً** — **فسقط منها ما يمرّ به كلُّ نداءٍ من
 * هاتف**: `auth_unavailable` يخرج من وسيط التوثيق نفسِه، **فقُرئ
 * لاتينيّةً على شاشةٍ عربيّة ولم يمسكه حارس.**
 *
 * **فصار التصنيفُ صريحاً لا ضمنيّاً**: **كلُّ رمزٍ يولد في `server`
 * إمّا معلَنٌ أنّه يبلغ الهاتف فيُطلَب له نصّ، وإمّا معلَنٌ أنّه
 * للإدارة وحدَها.** **ومجهولُ التصنيف يوقف الحارس** — **فلا يُضاف
 * رمزٌ في المحرّك ويمرّ بلا قرار.**
 */
const SERVER_MOBILE = new Set([
  // **قفلُ سكّر الدوام لنهاية دوام المنصّة** (٢٠٢٦-١٢-٠١) — يبلغ تطبيقَ الكابتن.
  "store_commission_required",
  "store_commission_invalid",
  "shift_locked",
  "shift_close_reason",
  "shift_not_locked",
  // **أضف فرع** (٢٠٢٦-١١-١١) — يبلغ تطبيقَ المتجر والمندوب عند الإرسال: طلبٌ مفتوحٌ بنفس الاسم (أو بلغ الحدَّ)،
  // وقرارٌ بُتّ فيه من قبل.
  "branch_request_pending",
  "branch_request_decided",
  // **وبابٌ لم يُفتح بعد** — **يبلغ الهواتفَ الأربعةَ كلَّها**: الزبونُ
  // يقرؤه عند الطلب، والسائقُ عند بدء الدوام، والمندوبُ عند ضمّ متجر.
  // **وهو غيرُ «ممنوع»**: لا يقول «لستَ أهلاً» بل «ليس الآن».
  "launch_closed",
  // ══════════════════════════════════════════════════════════════════
  // **ونيّةُ التوسّع تبلغ الزبونَ** (`CR`، ٢٠٢٦-٠٩-١٤)
  // ══════════════════════════════════════════════════════════════════
  //
  // **و«صارت الخدمةُ متاحة» خبرٌ سارٌّ لا عطب** — **يقع حين يوسّع
  // المكتبُ المنطقةَ بين قراءة الشاشة وضغطة الزبون.**
  //
  // **و«حالٌ لا توافق» يقع حين تتبدّل الحالُ تحت الزرّ** — **والشاشةُ
  // تُحدِّث نفسَها ولا تتّهم صاحبَها.**
  "service_now_available",
  "reason_mismatch",
  "auth_unavailable", "idempotency_reclaimed", "too_many_addresses",
  "already_returned", "merchant_no_returns", "order_not_returnable",
  "not_readyable", "reason_required", "never_picked_up",
  "payout_below_min", "payout_closed", "payout_not_allowed",
  "invite_required", "lead_already_converted", "lead_not_needs_info", "bad_bbox",
  // **وتعذّرُ بناءِ حمولةٍ آمنة** — يبلغ الزبونَ والمتجرَ لأنّ
  // البابَ بابُهما، **ونصُّه نصُّ العطب العامّ**: لا فعلَ لصاحب
  // الجهاز فيه، **ورسالةٌ تصفُ داخلَنا تُقلق ولا تُفيد.**
  "payload_unsafe",
  // **ومتجرٌ موقوفٌ يُقرأ ولا يُكتب فيه** (A4) — **يبلغ تطبيقَ المتجر**:
  // إن حاول كتابةً رغم شاشة الإيقاف يعود ٤٠٣، **فيُطلب له نصٌّ عربيّ.**
  "store_suspended",
  // **ولا دوامَ بعد حادثٍ قبل «السائقُ بخير»** (قرارُ المالك ٢٠٢٦-١٠-٠٤) — يبلغ تطبيقَ السائق.
  "accident_check_required",
  // **ما يضيفه السائقُ للخريطة، و«موقعك الصح هون؟»** (قرارات المالك ٢٠٢٦-١٠-٢١) — تطبيقا
  // السائق والزبون.
  "entrance_not_delivered",
  "entrance_too_far",
  "door_report_pending",
  "closure_reason",
  "landmark_name",
  "landmark_kind",
  // **«موجود من قبل»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — تطبيقُ السائق، ونصُّه في `notice`.
  "landmark_exists",
  "no_dropoff_suggestion",
  // **«اطلب الموقع من المستلم»** — حدّا تطبيق المتجر (٢٠٢٦-١٠-٢٩).
  "location_request_too_soon",
  "location_request_limit",
  // **الأمانة: صاحبُها ورقمُه وطلبُ موقعه** — تطبيقُ الزبون (٢٠٢٦-١٠-٣٠).
  "amanah_holder_required",
  "location_request_invalid",
  // **الطرفُ الآخر ما قال «نعم» بعد** (قرارُ المالك ٢٠٢٦-١١-٢٨) — تطبيقُ الزبون وموقعُه.
  "party_not_consented",
  // **عدّادُ الدرّاجة عند فتح الدوام وسكّره** (قرارُ المالك ٢٠٢٦-١١-٠٥) — تطبيقُ السائق.
  "odometer_required",
  "odometer_bad_km",
  "odometer_photo_required",
  "odometer_wrong_phase",
  "odometer_lower",
  "odometer_check",
  // **شروطُ العمل قبل فتح الدوام** — تطبيقُ السائق (قرارُ المالك ٢٠٢٦-١١-٠٥).
  "driver_terms_required",
  "terms_version_changed",
]);

/** **ما لا يبلغ هاتفاً** — أبوابُ الإدارة واللوحات. */
const SERVER_ADMIN = new Set([
  // **قبضُ مستحقّات الكابتن** — صفحةُ اللوحة وحدَها (٢٠٢٦-١٢-٠٧).
  "cycle_payout_nothing",
  "all_daily_confirm",
  "all_daily_admin_only",
  // **إخفاء/إظهار كل أصناف متجر** — صفحةُ اللوحة وحدَها (٢٠٢٦-١٢-٠٦).
  "bad_request",
  // **قرارُ طلب سكّر الدوام** — صفحةُ اللوحة وحدَها (٢٠٢٦-١٢-٠١).
  "shift_request_not_found",
  // **رسالةُ المتاجر** — صفحةُ اللوحة وحدَها (٢٠٢٦-١١-١٨).
  "store_message_no_whatsapp",
  "store_message_bot_not_ready",
  "store_message_empty",
  // **الخريطةُ من حركة السائقين** (٢٠٢٦-١١-٠٣) — أبوابُ اللوحة وحدَها.
  "candidate_decided",
  "place_decided",
  "oneway_decided",
  "bad_format",
  "map_learning_busy",
  "map_learning_no_roads",
  // **سببُ تصحيح العدّاد أو سماحِ فتح الدوام بلا صورة** — لوحةُ المراقبة وملفُّ السائق (٢٠٢٦-١١-٠٥).
  "odometer_note_required",
  // **إلغاءُ عقوبة تأخير فتح الدوام** — ملفُّ السائق باللوحة وحدَه (٢٠٢٦-١١-١٤).
  "late_shift_penalty_cancelled",
  // **رابطُ «أرسل موقعي» انتهى** — صفحةُ المستلِم العامّة على الويب وحدَها (٢٠٢٦-١٠-٢٩).
  "location_request_closed",
  // **رابطُ رأي الزبون بعد التسليم انتهى** — صفحةُ الويب العامّة وحدَها (٢٠٢٦-١١-٠٤).
  "feedback_request_closed",
  "free_delivery_invalid",
  // **قرارُ معلمٍ قُرّر من قبل** — لوحةُ العمليّات (٢٠٢٦-١٠-٢١).
  "landmark_decided",
  // **مزامنةُ الأمين** — تحميلُ البرنامج من لوحة الويب، وسطرُ القراءة من الإدارة (٢٠٢٦-١٠-١٩).
  "price_sync_agent_missing",
  "price_sync_query",
  // **إشعاراتُ المتصفّح بلا مفاتيح** — بابُ الويب وحدَه، لا يناديه هاتف (٢٠٢٦-١٠-١٧).
  "webpush_disabled",
  // **قطع الجهازُ الطلبَ قبل الردّ** — لا يصل الهاتفَ أصلاً (٢٠٢٦-١٠-١٤).
  "client_closed",
  // **الحسابُ المحذوفُ لا تتبدّل حالُه** — بابُ قائمة الحسابات في اللوحة (٢٠٢٦-١٠-٢٧).
  "account_deleted",
  "setting_conflict", "setting_placeholder_missing",
  // **حصّةُ المنصّة بالنسبة فوق ٩٠٪** — صفحةُ الإعدادات وحدَها (قرارُ المالك ٢٠٢٦-١٠-٢٧).
  "platform_share_over_max",
  // **سقفُ المصادر فوق الواحد ونسخةُ السائق لم تُفرض** — صفحةُ الإعدادات وحدَها (٢٠٢٦-١١-٠٥).
  "multistop_driver_not_forced",
  // **الطلبُ من أكثر من متجر: أفعالُ المكتب على الأقسام** (قرارُ المالك ٢٠٢٦-١١-٠٦) — اللوحةُ وحدَها.
  "part_collected", "transfer_target_in_order", "use_part_transfer", "compensation_store_required",
  "emergency_steps_pending", "emergency_step_done", "emergency_no_order",
  "emergency_no_driver", "emergency_bad_outcome", "emergency_outcome_stage",
  "emergency_halt_active",
  "expense_future_date", "expense_receipt_required", "expense_void_reason_required",
  "expense_void_self", "expense_category_inactive", "expense_bad_range",
  // قراراتُ المالك ٢٠٢٦-١٠-١٥ — المصروفاتُ والتعويضات: شاشةُ الإدارة وحدَها.
  "expense_employee_required", "expense_reject_reason_required", "expense_receipt_used",
  "expense_reorder_mismatch", "wallet_compensation_not_here",
  "report_range_inverted", "report_range_too_long",
  // قسمُ طلبات السحب (٢٠٢٦-١٠-٠٤) — قرارُ المالية من اللوحة.
  "payout_reason_required", "payout_amount_changed",
  "cash_close_pending", "cash_close_day_done", "shortfall_not_due", "note_required", "cash_opening_late",
  "treasury_missing", "treasury_over_balance",
  "app_file_missing", "app_not_android", "app_too_large", "bad_json",
  "app_wrong_package", "app_manifest_unreadable", "setting_read_only",
  "bad_placement", "city_bad_point", "city_bad_radius", "city_bad_reach",
  // شكوى تعويضُها بانتظار المالية (٢٠٢٦-١٠-٠٤) — قرارٌ من اللوحة.
  "ticket_awaiting_finance",
  "city_has_merchants", "city_needs_name", "claim_already_settled",
  "dispute_party_has_no_wallet", "division_in_use",
  "dispute_party_mismatch", "dispute_resolution_pending", "dispute_nothing_to_charge",
  "division_needs_governorate", "division_needs_name",
  "driver_already_compensated", "driver_has_open_orders", "duplicate_name",
  "compensation_not_pending",
  "goods_already_settled", "goods_flow_changed", "goods_ledger_mismatch",
  "order_has_no_driver", "order_not_failed", "order_still_open",
  "role_exists", "section_has_items", "section_name_taken", "section_move_target",
  "not_test_data", "test_store_has_orders", "step_up_invalid", "step_up_required",
   "transfer_same_merchant",
  "transfer_too_late", "transfer_after_pickup", "bad_channel", "no_merchant_phone",
  // **مقابلُ التحويل يختاره الموظّف** (٢٠٢٦-١٠-٠٣) — بابُ الإدارة وحدَه.
  "transfer_mapping_invalid", "transfer_item_wrong_store", "transfer_item_unavailable",
  // **لوحةُ الطلبات** (قراراتُ المالك ٢٠٢٦-١٠-٠٤) — «لدي توصيلة» لا تُحوَّل،
  // وحسمُ البضاعة وتعويضُ المتجر بابان للإدارة وحدَها.
  "transfer_delivery_kind", "goods_compensation_finance", "goods_not_handed",
  "goods_wrong_place", "goods_compensation_cap", "goods_already_compensated",
  // **«ما في تعويض»** (قرارُ المالك ٢٠٢٦-١٠-٢٧) — بابُ الماليّة في اللوحة وحدَه.
  "goods_comp_none", "goods_comp_pending",
  "compensation_above_cap", "compensation_ambiguous", "compensation_duplicate",
  "driver_off_shift", "order_already_taken",
  // ── staging-only QA fixtures (qa/* endpoints; never reach a real mobile client) ──
  "qa_bad_target", "qa_fault_injected", "qa_flag_not_allowed",
  "qa_needs_custom_cash", "qa_no_backward", "qa_no_driver",
  "qa_no_driver_on_order", "qa_no_free_item", "qa_no_gov_for_point",
  "qa_normal_accepted_only", "qa_normal_cash_only", "qa_not_customer_only",
  "qa_not_qa_order", "qa_order_off_ladder", "qa_phone_not_allowed",
  "qa_seed_kind_not_allowed", "qa_no_option",
  "qa_not_rep_only", "qa_money_key_not_allowed", "qa_release_key_not_allowed",
  "qa_no_open_order", "qa_multiple_open_orders",
  "qa_not_qa_driver", "qa_whatsapp_not_qa", "qa_driver_off_shift", "qa_multi_stop_unsupported",
  "qa_coverage_zone_exists",
  "qa_no_closed_order",
  "qa_boundary_near_midnight", "qa_no_default_address", "qa_no_zone_for_address",
  // **قسمُ الحسابات** (قراراتُ المالك ٢٠٢٦-١٠-٠٤) — أبوابُ اللوحة وحدَها.
  "phone_change_pending", "second_person_required", "wallet_note_required",
  "wallet_over_cap", "wallet_payout_not_here", "self_approve", "request_decided",
  "advance_not_eligible",
  "obligation_closed", "obligation_over_amount", "obligation_note_required",
  "obligation_request_pending", "writeoff_owner_only",
  "idempotency_key_required",
  // «طلبات التوسّع» — إبلاغُ مكانٍ لم يُغطَّ بعد (لوحةٌ لا هاتف).
  "not_covered",
  // **قسمُ الأدوار والصلاحيّات** (قراراتُ المالك ٢٠٢٦-١٠-٠٤) — شاشةُ الأدوار وحدَها.
  "role_protected", "role_account_type", "role_legacy", "roles_manage_scope",
  "roles_manage_owner_only", "role_not_deletable", "role_not_empty",
  // **ومن يتحمّل نصيبَ المندوب عند الاسترجاع** (قرارُ المالك ٢٠٢٦-١٠-١٦) — بابُ اللوحة وحدَه.
  "refund_bad_rep_share", "refund_rep_share_no_party",
  // **«من متجر غير تابع لنا»** (قرارُ المالك ٢٠٢٦-١٠-٢٩) — زرُّ بطاقة الطلب في اللوحة وحدَه.
  "ext_store_not_standard", "ext_store_bad_status", "ext_store_wallet", "ext_store_money_moved",
  // **«طلبات الواتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — نموذجُ اللوحة وحدَه.
  "wa_store_required", "wa_store_conflict", "wa_store_unavailable", "wa_fee_out_of_range",
  "wa_fee_below_share", "wa_not_whatsapp", "wa_cancel_after_pickup", "wa_bot_not_pending",
  // **طلبٌ بلا موقعٍ للمستلِم وتصحيحُ عنوانه** (ملحقُ المالك ٢٠٢٦-١١-٠٥).
  "wa_fee_required", "wa_address_closed",
  // **«أمانة من شخص»** (قرارُ المالك ٢٠٢٦-١١-١١) — نموذجُ اللوحة ونزولُ الطلب بيد المكتب.
  "wa_amanah_sender_required", "wa_amanah_store", "wa_same_phone", "wa_pickup_pending",
  // **مكافأةُ بلاغ «طلب رقمي»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — زرُّ التذكرة في اللوحة وحدَه.
  "reward_not_eligible", "reward_already_granted",
]);

const found = new Map();
for (const pkg of PACKAGES) {
  const dir = join(repo, "backend/internal", pkg);
  for (const name of readdirSync(dir)) {
    const full = join(dir, name);
    if (statSync(full).isDirectory() || !name.endsWith(".go")) continue;
    if (name.endsWith("_test.go")) continue;
    const src = readFileSync(full, "utf8");
    for (const m of src.matchAll(/httpx\.NewError\([^,]+,\s*"([a-z0-9_]+)"/g)) {
      if (!found.has(m[1])) found.set(m[1], `${pkg}/${name}`);
    }
  }
}

// ── ورموزُ `server`: مصنَّفةٌ صراحةً أو يقف الحارس ──────────────────
const serverDir = join(repo, "backend/internal/server");
const serverCodes = new Map();
for (const name of readdirSync(serverDir)) {
  if (!name.endsWith(".go") || name.endsWith("_test.go")) continue;
  const src = readFileSync(join(serverDir, name), "utf8");
  for (const m of src.matchAll(
    /httpx\.NewError\([\s\S]*?"([a-z0-9_]+)"\s*,\s*"[a-z0-9_.]+"/g,
  )) {
    if (!serverCodes.has(m[1])) serverCodes.set(m[1], `server/${name}`);
  }
}
const unclassified = [...serverCodes].filter(
  ([code]) =>
    !SERVER_MOBILE.has(code) && !SERVER_ADMIN.has(code) && !known.has(code),
);
if (unclassified.length > 0) {
  console.error("رموزُ خطأٍ في `server` بلا تصنيف — أتبلغ الهاتفَ أم لا؟");
  for (const [code, where] of unclassified) {
    console.error(`  · «${code}» (${where}) — يُصنَّف في SERVER_MOBILE أو SERVER_ADMIN`);
  }
  process.exit(1);
}
for (const code of SERVER_MOBILE) {
  if (!found.has(code)) found.set(code, serverCodes.get(code) ?? "server");
}

const missing = [...found].filter(([code]) => !known.has(code));
if (missing.length > 0) {
  console.error("رموزُ خطأٍ يردّها المحرّكُ بلا عربيّةٍ في التطبيق:");
  for (const [code, where] of missing) {
    console.error(`  · «${code}» (${where}) — يُعرض خامّاً على شاشةٍ عربيّة`);
  }
  process.exit(1);
}
console.log(
  `رموزُ الخطأ مترجَمة — ${found.size} رمزاً يردّها المحرّكُ وكلُّها بعربيّة.`,
);
