"use client";

/** **انتقل إلى الإعدادات** — الرابطُ القديمُ يفتح موضعَه الجديد. */

import { useEffect } from "react";
import { useRouter } from "next/navigation";

export default function Moved() {
  const router = useRouter();
  useEffect(() => {
    router.replace("/dashboard/settings?topic=merchants");
  }, [router]);
  return null;
}
