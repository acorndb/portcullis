import { useId } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { cn } from "@/shared/lib/utils";

/**
 * Portcullis brand mark: a dark gatehouse tower carrying a cool rim light
 * along its crown, its doorway cut out and lit from within by a warm torch
 * glow that the silhouetted portcullis grille cuts into — the gate the
 * product is named after, with the light of the data behind it. Layered
 * gradients (indigo body, amber-rose glow) plus the halo pooling under the
 * gate give the mark depth on light and dark surfaces alike. Gradient ids are
 * per-instance because the mark mounts in several places at once; the link
 * carries the product name so the glyph is never the sole brand carrier.
 */
export function BrandLogo({ className }: { className?: string }) {
  const { t } = useTranslation();
  const name = t("app.name");
  const uid = useId().replace(/[^a-zA-Z0-9]/g, "");
  const id = (part: string) => `${uid}${part}`;
  const url = (part: string) => `url(#${uid}${part})`;
  const tower = "M12 58V27C12 15.4 20.9 6 32 6s20 9.4 20 21v31Z";
  const doorway = "M22 58V31c0-5.8 4.5-10.5 10-10.5S42 25.2 42 31v27Z";
  return (
    <Link
      to="/workspace"
      aria-label={name}
      className={cn("flex min-w-0 items-center gap-2 overflow-hidden", className)}
    >
      <svg viewBox="0 0 64 64" className="size-8 shrink-0" role="img" aria-hidden="true">
        <defs>
          <linearGradient id={id("body")} x1="32" y1="6" x2="32" y2="58" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#3730a3" />
            <stop offset="0.5" stopColor="#1c1950" />
            <stop offset="1" stopColor="#0c0a28" />
          </linearGradient>
          <radialGradient id={id("glow")} cx="32" cy="45" r="26" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#fffbeb" />
            <stop offset="0.3" stopColor="#fcd34d" />
            <stop offset="0.65" stopColor="#fb7185" />
            <stop offset="1" stopColor="#c026d3" />
          </radialGradient>
          <linearGradient id={id("rim")} x1="32" y1="6" x2="32" y2="44" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#a5b4fc" stopOpacity="0.85" />
            <stop offset="1" stopColor="#a5b4fc" stopOpacity="0" />
          </linearGradient>
          <linearGradient id={id("bars")} x1="32" y1="26" x2="32" y2="54" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#221e52" />
            <stop offset="1" stopColor="#0e0c2c" />
          </linearGradient>
          <linearGradient id={id("arch")} x1="32" y1="20" x2="32" y2="38" gradientUnits="userSpaceOnUse">
            <stop offset="0" stopColor="#1e1b4b" stopOpacity="0.55" />
            <stop offset="1" stopColor="#1e1b4b" stopOpacity="0" />
          </linearGradient>
          <clipPath id={id("doorway")}>
            <path d={doorway} />
          </clipPath>
          <filter id={id("halo")} x="-60%" y="-60%" width="220%" height="220%">
            <feGaussianBlur stdDeviation="2.6" />
          </filter>
          <mask id={id("gate")}>
            <rect width="64" height="64" fill="#fff" />
            <path d={doorway} fill="#000" />
          </mask>
        </defs>
        <path d={doorway} fill={url("glow")} filter={url("halo")} opacity="0.75" />
        <path d={tower} fill={url("body")} mask={url("gate")} />
        <path
          d="M12 58V27C12 15.4 20.9 6 32 6s20 9.4 20 21v31"
          fill="none"
          stroke={url("rim")}
          strokeWidth="1.2"
        />
        <path d={doorway} fill={url("glow")} />
        <g clipPath={url("doorway")}>
          <rect x="22" y="20" width="20" height="18" fill={url("arch")} />
        </g>
        <g fill={url("bars")}>
          <rect x="24.8" y="26.5" width="3" height="25" rx="1.5" />
          <rect x="30.5" y="26.5" width="3" height="27.5" rx="1.5" />
          <rect x="36.2" y="26.5" width="3" height="25" rx="1.5" />
          <rect x="23.5" y="34" width="17" height="3" rx="1.5" />
        </g>
      </svg>
      <span className="hide-menu truncate text-[15px] font-semibold tracking-[-0.01em] group-data-[state=collapsed]:hidden">
        {name}
      </span>
    </Link>
  );
}
