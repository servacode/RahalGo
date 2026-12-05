"use client";

/**
 * **ملفُّ المتجر — كيانٌ لا شخص.**
 *
 * # لماذا لزم
 *
 * بُني الملفُّ الشخصيُّ للأشخاص (`users/[id]`) فجمع كلَّ ما يخصّهم. **والمتجرُ
 * لا ملفَّ له**: قائمتُه وساعاتُه ومخالفاتُه وعمولتُه ومبيعاتُه **كلُّها في
 * نوافذَ منبثقةٍ داخل جدول** — تُفتح واحدةً وتُغلق لتُفتح أخرى، **ولا تُرى
 * صورتُه مجتمعةً.**
 *
 * **وهو أعقدُ من إنسان**: للإنسان هاتفٌ ورصيد، وللمتجر ثلاثون صنفاً وسبعةُ
 * أيّامِ دوامٍ وعدّادُ مخالفاتٍ يقود إلى حظر.
 *
 * # والمتجرُ ليس صاحبَه
 *
 * `owner_user_id` حسابٌ آخر له ملفُّه، **وقد يتغيّر ويبقى المتجرُ**. فالرابطُ
 * بينهما ظاهرٌ ولا يُدمجان: **مخالفاتُ المتجر لا تُحسب على من اشتراه أمس.**
 */

import { useCallback, useEffect, useState } from "react";
import { useParams, useRouter } from "next/navigation";
import { useAuth } from "@/lib/auth";
import BulkAvailability from "@/components/admin/BulkAvailability";
import { getMessages, defaultLocale, fmtNum, fmtDate, errorText, fmtStoreNo } from "@rahalgo/i18n";
import {
  Tabs,
  type TabDef,
  Badge,
  Button,
  StoreHours,
  MenuManager,
  type MenuPaths,
  LoadingState,
  StatGrid,
  StatCard,
  IconStore,
  IconPrev,
  IconUser,
  IconWarning,
  IconOrder,
  IconBalance,
  IconDate,
  IconCamera,
  IconEdit,
} from "@rahalgo/ui";
import DrinksAdmin from "@/components/admin/market/DrinksAdmin";
import ImageUpload, { MediaThumb, useImagePicker } from "@/components/admin/ImageUpload";
import { api, mediaUrl } from "@/lib/api";
import ViolationsModal from "@/components/admin/ViolationsModal";
import { MerchantModal, type Merchant as EditableMerchant } from "@/components/admin/MerchantModal";
import { MerchantSettlement } from "@/components/admin/MerchantSettlement";
import { UnpaidCommissions } from "@/components/admin/orders/StoreCommission";
import PriceSyncAdmin from "@/components/admin/PriceSyncAdmin";
import { DeleteMerchantButton, OrderPhonesAdmin, StoreStaffAdmin } from "@/components/admin/StoreStaffAdmin";
import { storeStatusVariant } from "@/components/admin/StoreActions";
import { commissionText } from "@/components/admin/ProfileRoleTabs";
import { NotAllowed } from "@/components/admin/accounts/ProfileParts";
import { useCanCall } from "@/lib/policy";
import { MerchantAnnounce } from "@/components/admin/MerchantAnnounce";

const m = getMessages(defaultLocale);
const P = m.admin.merchantProfile;

const MERCHANT_STATUS: Record<string, string> = {
  active: m.admin.merchants.active,
  inactive: m.admin.merchants.inactive,
  suspended: m.admin.merchants.suspended,
};

interface Merchant {
  id: string;
  /** **رقمُه القصير** («#M-1045») — يفرّق بين متجرين باسمٍ واحد. */
  number: number;
  name: string;
  phone: string;
  address_text: string;
  category_name: string;
  status: string;
  owner_user_id: string | null;
  owner_phone: string | null;
  sales_rep_phone: string | null;
  violations: number;
  /** **نسبتُه الخاصّة** — وفراغُها: يتبع العامّة (قرارُ المالك ٢٠٢٦-١٠-٠٤). */
  commission_percent: number | null;
  general_commission_percent: number;
  /** **بمنزلتين** (١٫٥) — والصحيحتان أعلاه مقرَّبتان للعرض القديم (٢٠٢٦-١٠-١٨). */
  commission_percent_exact?: number | null;
  general_commission_percent_exact?: number;
  emergency_closed: boolean;
  /** أيستردّ بضاعةَ طلبٍ تعذّر تسليمُه — وعليه يظهر زرُّ الردّ في الطلبات. */
  accepts_returns: boolean;
  /** هل لديه برنامج الأمين (٢٠٢٦-١١-٠٦) — بدونه لا مزامنةَ أسعار ولا رمزَ مادّة. */
  uses_ameen?: boolean;
  /** مفتاح «أضف أصناف بصورة واتساب» لهذا المتجر (٢٠٢٦-١١-١٠) — الافتراضي تشغيل. */
  wa_items_enabled?: boolean;
  /** «أسعاره ممكن تتغيّر» — تنبيهٌ للزبون في صفحة المتجر والسلّة (٢٠٢٦-١٢-٠٦). */
  price_may_change?: boolean;
  /** طريقةُ تسويةِ مستحقّاته — نقدٌ أو محفظة (الأدمنُ ذو الصلاحيّة الماليّة يغيّرها). */
  settlement_method: "cash" | "wallet";
  /** **الشعار** — يُرى في رأس الملفّ، وفراغُه أيقونةُ متجر. */
  logo_url?: string | null;
  logo_thumb_url?: string | null;
  /** **«متجر مميّز»** في شريط السوق وترتيبُه (٢٠٢٦-١٠-١٨). */
  featured?: boolean;
  featured_order?: number;
  created_at: string;
}

/** مساراتُ القائمة من باب الإدارة — الحارسُ في الخادم يختلف والشكلُ واحد. */
const PATHS: MenuPaths = {
  menu: (id) => `/api/v1/admin/merchants/${id}/menu`,
  items: (id) => `/api/v1/admin/merchants/${id}/menu/items`,
  item: (id) => `/api/v1/admin/menu/items/${id}`,
  platformSections: () => `/api/v1/admin/sections`,
  merchant: (id) => `/api/v1/admin/merchants/${id}`,
};

type Tab = "overview" | "menu" | "hours" | "orders";

export default function MerchantProfilePage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [mr, setMr] = useState<Merchant | null>(null);
  const [tab, setTab] = useState<Tab>("overview");
  const [violationsOpen, setViolationsOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [error, setError] = useState("");
  const [savingReturns, setSavingReturns] = useState(false);
  const [savingAmeen, setSavingAmeen] = useState(false);
  const [savingWaItems, setSavingWaItems] = useState(false);
  const [savingPriceNotice, setSavingPriceNotice] = useState(false);
  const [menuKey, setMenuKey] = useState(0);
  // **ومن لا يملك قراءةَ المتجر لا يُنادي بابَه** (فحصُ المتصفّح ٢٠٢٦-١٠-٠٥):
  // المالية تصل الصفحةَ من ملفّ صاحب المتجر، فكانت تُردّ ٤٠٣ وتُعرض
  // رسالةَ الخطأ حمراءَ بدل «غير مسموح».
  const canCall = useCanCall();
  const { can } = useAuth();
  const canMarket = can("market.manage");
  const canRead = canCall("GET", "/merchants/{id}");
  const canEditMenu = canCall("POST", "/merchants/{id}/menu/items");
  const canEdit = canCall("PATCH", "/merchants/{id}");
  const canEditHours = canCall("PUT", "/merchants/{id}/hours");
  const canViolations = canCall("GET", "/merchants/{id}/violations");

  // **الضغطُ على اللوغو يفتح ملفّات الجهاز فوراً** (قرارُ المالك ٢٠٢٦-١٠-٢٦).
  const logoPicker = useImagePicker({
    kind: "merchant_logo",
    onUploaded: async (mediaID) => {
      await api(`/api/v1/admin/merchants/${id}`, { method: "PATCH", body: JSON.stringify({ logo_media_id: mediaID }) });
      await load();
    },
    onError: (msg) => setError(msg),
  });

  const load = useCallback(async () => {
    if (!canRead) return;
    try {
      setMr(await api<Merchant>(`/api/v1/admin/merchants/${id}`));
      setError("");
    } catch (err) {
      setError(errorText(err));
    }
  }, [id, canRead]);

  /** **«لديه برنامج الأمين؟»** — يُحفظ فوراً ثمّ يُعاد التحميل. */
  const setUsesAmeen = useCallback(
    async (v: boolean) => {
      setSavingAmeen(true);
      try {
        await api(`/api/v1/admin/merchants/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ uses_ameen: v }),
        });
        await load();
      } catch (err) {
        setError(errorText(err));
      } finally {
        setSavingAmeen(false);
      }
    },
    [id, load],
  );

  /** **مفتاح بوت أصناف الواتساب لهذا المتجر** — يُحفظ فوراً ثمّ يُعاد التحميل. */
  const setWaItems = useCallback(
    async (v: boolean) => {
      setSavingWaItems(true);
      try {
        await api(`/api/v1/admin/merchants/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ wa_items_enabled: v }),
        });
        await load();
      } catch (err) {
        setError(errorText(err));
      } finally {
        setSavingWaItems(false);
      }
    },
    [id, load],
  );

  /** **تنبيه «أسعاره ممكن تتغيّر»** — يُحفظ فوراً ثمّ يُعاد التحميل. */
  const setPriceNotice = useCallback(
    async (v: boolean) => {
      setSavingPriceNotice(true);
      try {
        await api(`/api/v1/admin/merchants/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ price_may_change: v }),
        });
        await load();
      } catch (err) {
        setError(errorText(err));
      } finally {
        setSavingPriceNotice(false);
      }
    },
    [id, load],
  );

  /** بندُ الاسترداد — يُحفظ فوراً ثمّ يُعاد التحميلُ ليُقرأ من القاعدة. */
  const setAcceptsReturns = useCallback(
    async (v: boolean) => {
      setSavingReturns(true);
      try {
        await api(`/api/v1/admin/merchants/${id}`, {
          method: "PATCH",
          body: JSON.stringify({ accepts_returns: v }),
        });
        await load();
      } catch (err) {
        setError(errorText(err));
      } finally {
        setSavingReturns(false);
      }
    },
    [id, load],
  );

  useEffect(() => {
    void load();
  }, [load]);

  if (!canRead) return <NotAllowed />;
  if (error) return <p className="py-10 text-center text-danger">{error}</p>;
  if (!mr) return <LoadingState />;

  const TABS: TabDef<Tab>[] = [
    { key: "overview", label: P.tabs.overview, icon: IconStore },
    { key: "menu", label: P.tabs.menu, icon: IconOrder },
    { key: "hours", label: P.tabs.hours, icon: IconDate },
    { key: "orders", label: P.tabs.orders, icon: IconOrder },
  ];

  return (
    <div>
      <button
        onClick={() => router.push("/dashboard/users")}
        className="mb-3 flex items-center gap-1.5 text-sm text-ink-muted hover:text-ink"
      >
        <IconPrev size={15} />
        {P.back}
      </button>

      <div className="mb-4 flex flex-wrap items-start gap-3">
        <button
          type="button"
          title={m.admin.market.stores.changeLogo}
          aria-label={m.admin.market.stores.changeLogo}
          disabled={!canEdit || logoPicker.busy}
          onClick={logoPicker.open}
          className="group relative h-14 w-14 shrink-0 overflow-hidden rounded-card bg-field ring-1 ring-line enabled:hover:ring-primary"
        >
          {mr.logo_thumb_url || mr.logo_url ? (
            // eslint-disable-next-line @next/next/no-img-element
            <img src={mediaUrl(mr.logo_thumb_url ?? mr.logo_url) ?? ""} alt={mr.name} className="h-full w-full object-cover" />
          ) : (
            <span className="flex h-full items-center justify-center">
              <IconStore size={26} className="text-primary-dark" />
            </span>
          )}
          {canEdit && (
            <span className="absolute bottom-0.5 start-0.5 inline-flex h-5 w-5 items-center justify-center rounded-full bg-surface text-ink elev-1">
              <IconCamera size={11} />
            </span>
          )}
        </button>
        {logoPicker.input}
        <div className="min-w-0 flex-1">
          <h1 className="heading-page">
            {mr.name}{" "}
            <span className="text-sm font-normal text-ink-muted">{fmtStoreNo(mr.number)}</span>
          </h1>
          <p className="text-sm text-ink-muted">
            {mr.category_name} · <span dir="ltr">{mr.phone}</span>
          </p>
          <p className="text-xs text-ink-muted">{mr.address_text}</p>
        </div>
        <div className="flex shrink-0 flex-wrap items-center gap-2">
          <Badge variant={storeStatusVariant(mr.status)}>
            {MERCHANT_STATUS[mr.status] ?? mr.status}
          </Badge>
          {/* **والإغلاقُ الطارئ يُعلَن** — يتجاوز الجدولَ ويُظهره مغلقاً فوراً. */}
          {mr.emergency_closed && <Badge variant="danger">{m.admin.hours.emergencyActive}</Badge>}
          {mr.featured && (
            <Badge variant="accent">{`${m.admin.merchants.featuredBadge} · ${fmtNum(mr.featured_order ?? 0)}`}</Badge>
          )}
        </div>
      </div>

      <StatGrid>
        <StatCard
          label={m.admin.merchants.commission}
          value={commissionText(
            mr.commission_percent_exact !== undefined ? mr.commission_percent_exact : mr.commission_percent,
            mr.general_commission_percent_exact ?? mr.general_commission_percent,
          )}
          icon={IconBalance}
        />
        <StatCard label={P.violations} value={fmtNum(mr.violations)} icon={IconWarning} />
        <StatCard label={P.joined} value={fmtDate(mr.created_at)} icon={IconDate} />
      </StatGrid>

      <div className="mt-4 flex flex-wrap gap-2">
        {/* **وتعديلُ المتجر من صفحته** (بلاغُ المالك ٢٠٢٦-١٠-٠٧: «ما في خيار تعديل») — الاسمُ والتصنيفُ
            والهاتفُ والعنوان. كان الزرُّ في صفحة حساب صاحبه وحدَها. */}
        {canEdit && (
          <Button variant="secondary" onClick={() => setEditOpen(true)}>
            <span className="flex items-center gap-1.5">
              <IconEdit size={15} />
              {m.admin.merchants.edit}
            </span>
          </Button>
        )}
        {canViolations && (
          <Button variant="secondary" onClick={() => setViolationsOpen(true)}>
            <span className="flex items-center gap-1.5">
              <IconWarning size={15} />
              {m.admin.merchants.violationsLog.viewLog}
            </span>
          </Button>
        )}
        {/* **وصاحبُه حسابٌ آخر له ملفُّه** — والرابطُ ظاهرٌ ولا يُدمجان. */}
        {mr.owner_user_id && (
          <Button
            variant="secondary"
            onClick={() => router.push(`/dashboard/users/${mr.owner_user_id}`)}
          >
            <span className="flex items-center gap-1.5">
              <IconUser size={15} />
              {P.owner}
              {mr.owner_phone && <span dir="ltr">· {mr.owner_phone}</span>}
            </span>
          </Button>
        )}
      </div>

      <Tabs className="mb-4 mt-5" items={TABS} value={tab} onChange={setTab} />

      {tab === "overview" && (
        <>
        <dl className="grid grid-cols-1 gap-3 surface p-4 sm:grid-cols-2">
          <Row label={m.terms.phone} value={mr.phone} ltr />
          <Row label={P.address} value={mr.address_text} />
          <Row label={m.terms.category} value={mr.category_name} />
          <Row label={P.rep} value={mr.sales_rep_phone ?? "—"} ltr />
          {/* **بندٌ في الاتّفاق لا رأيٌ يُبديه ساعتَها.**

              عليه يظهر زرُّ «رُدّت إلى المتجر» حين يتعذّر تسليمُ طلبٍ من
              عنده — **ومن يملك تغييرَه وحدَه يغلقه ساعةَ تُردّ إليه بضاعة.**
              فموضعُه هنا لا في شاشته. (قرارُ المالك ٢٠٢٦-٠٨-٠٤.) */}
          <div className="flex items-center justify-between gap-3 sm:col-span-2">
            <dt className="shrink-0 text-sm text-ink-muted">{P.acceptsReturns}</dt>
            <dd className="flex gap-1">
              {[true, false].map((v) => (
                <button
                  key={String(v)}
                  type="button"
                  disabled={savingReturns || !canEdit}
                  onClick={() => void setAcceptsReturns(v)}
                  className={`rounded-control border px-3 py-1 text-sm transition-colors ${
                    mr.accepts_returns === v
                      ? "border-accent bg-accent-tint font-medium"
                      : "border-line text-ink-muted hover:border-accent-edge"
                  }`}
                >
                  {v ? P.returnsYes : P.returnsNo}
                </button>
              ))}
            </dd>
          </div>
          <div className="flex items-center justify-between gap-3 sm:col-span-2">
            <dt className="shrink-0 text-sm text-ink-muted">{P.usesAmeen}</dt>
            <dd className="flex gap-1" data-testid="admin-uses-ameen">
              {[true, false].map((v) => (
                <Button
                  key={String(v)}
                  size="sm"
                  variant={(mr.uses_ameen === true) === v ? "primary" : "secondary"}
                  disabled={savingAmeen || !canEdit}
                  onClick={() => void setUsesAmeen(v)}
                >
                  {v ? P.ameenYes : P.ameenNo}
                </Button>
              ))}
            </dd>
          </div>
          <div className="flex items-center justify-between gap-3 sm:col-span-2">
            <dt className="shrink-0 text-sm text-ink-muted">{P.waItems}</dt>
            <dd className="flex gap-1" data-testid="admin-wa-items">
              {[true, false].map((v) => (
                <Button
                  key={String(v)}
                  size="sm"
                  variant={(mr.wa_items_enabled !== false) === v ? "primary" : "secondary"}
                  disabled={savingWaItems || !canEdit}
                  onClick={() => void setWaItems(v)}
                >
                  {v ? P.waItemsOn : P.waItemsOff}
                </Button>
              ))}
            </dd>
          </div>
          <div className="flex items-center justify-between gap-3 sm:col-span-2">
            <dt className="shrink-0 text-sm text-ink-muted">{P.priceMayChange}</dt>
            <dd className="flex gap-1" data-testid="admin-price-may-change">
              {[true, false].map((v) => (
                <Button
                  key={String(v)}
                  size="sm"
                  variant={(mr.price_may_change === true) === v ? "primary" : "secondary"}
                  disabled={savingPriceNotice || !canEdit}
                  onClick={() => void setPriceNotice(v)}
                >
                  {v ? P.priceMayChangeOn : P.priceMayChangeOff}
                </Button>
              ))}
            </dd>
          </div>
        </dl>
        <MerchantSettlement merchantId={mr.id} method={mr.settlement_method} onChanged={load} />
        {/* **عمولاتٌ ما دفعها المتجر** (قرارُ المالك ٢٠٢٦-١٢-٠٢). */}
        <UnpaidCommissions merchantId={mr.id} />
        {/* **«انضمّ متجر جديد» — و«لا ترسل»** (قرارُ المالك ٢٠٢٦-١٠-٢١). */}
        <MerchantAnnounce merchantId={mr.id} canManage={canCall("PATCH", "/merchants/{id}/announce")} />
        {/* **مزامنةُ الأمين — فنيّ** (٢٠٢٦-١٠-١٩). */}
        {/* **موظّفو المتجر ورقمُ الطلبات بحسب الدوام** (قرارُ المالك ٢٠٢٦-١٠-٢٠). */}
        <StoreStaffAdmin merchantId={mr.id} canManage={canCall("POST", "/merchants/{id}/staff")} />
        <OrderPhonesAdmin merchantId={mr.id} canManage={canCall("PUT", "/merchants/{id}/order-phones")} />
        {canEditMenu && mr.uses_ameen === true && <PriceSyncAdmin merchantId={mr.id} />}
        {canCall("DELETE", "/merchants/{id}") && (
          <DeleteMerchantButton merchantId={mr.id} name={mr.name} onDeleted={() =>
            /* **بعد الحذف إلى قائمة المتاجر الموجودة** — `/dashboard/merchants` بلا صفحةٍ فكان يردّ ٤٠٤
               (دفعةُ التصميم ١). تبويبُ «المتاجر» في السوق لمن يملكه، وإلّا الحساباتُ مفلترةً بأصحاب المتاجر. */
            router.push(canMarket ? "/dashboard/sections?tab=stores" : "/dashboard/users?role=merchant")
          } />
        )}
        </>
      )}
      {tab === "menu" && <DrinksAdmin merchantId={mr.id} canEdit={canEditMenu} />}
      {tab === "menu" && canEditMenu && (
        <BulkAvailability merchantId={mr.id} onDone={() => setMenuKey((k) => k + 1)} />
      )}
      {tab === "menu" && (
        <MenuManager
          key={menuKey}
          api={api}
          paths={PATHS}
          merchantID={mr.id}
          mediaUrl={mediaUrl}
          showSalePrice
          readOnly={!canEditMenu}
          // **وصورةُ الصنف تُبدَّل من هنا** (قرارُ المالك ٢٠٢٦-١٠-٢٥: «الأدمن يقدر يغيّر الصورة»).
          imageUpload={(initialUrl, onChange) => (
            <ImageUpload kind="menu_item" label={m.shared.menuEditor.itemImage} initialUrl={initialUrl} onChange={onChange} />
          )}
          thumb={(url, alt) => <MediaThumb url={url} alt={alt} fallback={alt} size={48} />}
        />
      )}
      {tab === "hours" && (
        <div className="surface p-4">
          <StoreHours
            api={api}
            path={`/api/v1/admin/merchants/${mr.id}/hours`}
            readOnly={!canEditHours}
            emergency={canEdit ? {
              value: mr.emergency_closed,
              save: async (v) => {
                await api(`/api/v1/admin/merchants/${mr.id}`, {
                  method: "PATCH",
                  body: JSON.stringify({ emergency_closed: v }),
                });
                await load();
              },
            } : undefined}
          />
        </div>
      )}
      {tab === "orders" && (
        /* **وطلباتُه في شاشتها** — الجدولُ هناك يحمل كلَّ أزراره، **ونسخُه
           هنا يجعل زرّاً يُصلَح في موضعٍ ويبقى معطوباً في الآخر.** */
        <div className="surface p-6 text-center">
          <p className="mb-3 text-sm text-ink-muted">{P.ordersHint}</p>
          {/* **بمعرّف المتجر لا باسمه** (سجلُّ الطلبات ٢٠٢٦-١٠-٠٤، المشكلة ٢) — البحثُ
              لا يعرف أسماءَ المتاجر، فكان يفتح سجلّاً فارغاً دائماً. */}
          <Button onClick={() => router.push(`/dashboard/history?merchant=${encodeURIComponent(mr.id)}`)}>
            {P.openOrders}
          </Button>
        </div>
      )}

      {editOpen && (
        <MerchantModal
          merchant={mr as unknown as EditableMerchant}
          onClose={() => setEditOpen(false)}
          onSaved={() => {
            setEditOpen(false);
            void load();
          }}
        />
      )}
      {violationsOpen && (
        <ViolationsModal
          merchant={mr}
          onClose={() => setViolationsOpen(false)}
          onChanged={load}
        />
      )}
    </div>
  );
}

function Row({ label, value, ltr }: { label: string; value: string; ltr?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <dt className="shrink-0 text-sm text-ink-muted">{label}</dt>
      <dd className="min-w-0 truncate font-medium" dir={ltr ? "ltr" : undefined}>
        {value || "—"}
      </dd>
    </div>
  );
}
