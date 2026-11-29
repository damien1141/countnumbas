// The Countnumbas mark: three ascending bars with dots, matching the favicon
// exactly so the browser tab and the app header show the same identity.
//
// The artwork is inlined rather than loaded from /favicon.svg so it inherits
// `currentColor` and can be tinted per surface (sidebar, login, empty states)
// without shipping multiple variants.
//
// Sizing note: the 64-unit viewBox contains the favicon's own padding — the
// glyph occupies only ~46% of it. So `size` is the TILE size, not the glyph
// size: pass the same dimension as the box the mark sits in and the artwork
// renders at the same visual weight as the favicon. Rendering it smaller than
// its tile shrinks it twice, once by the viewBox padding and again by the
// explicit size, which is what made the sidebar mark look undersized.

export function Logo({ size = 20, class: cls = '' }: { size?: number; class?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      aria-hidden="true"
      class={cls}
    >
      {/* Bars and dots use currentColor so the mark adapts to its surface. */}
      <g
        stroke="currentColor"
        stroke-width="4"
        stroke-linecap="round"
        fill="none"
      >
        <path d="M20 44V27" />
        <path d="M32 44V20" />
        <path d="M44 44V34" />
      </g>
      <circle cx="20" cy="22" r="2.6" fill="currentColor" />
      <circle cx="32" cy="15" r="2.6" fill="currentColor" />
      <circle cx="44" cy="29" r="2.6" fill="currentColor" />
    </svg>
  );
}
