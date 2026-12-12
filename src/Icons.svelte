<script lang="ts">
  export let name:
    | "logo"
    | "refresh"
    | "settings"
    | "bell"
    | "globe"
    | "activity"
    | "circle-check"
    | "plus"
    | "close"
    | "play"
    | "pause-bars"
    | "folder"
    | "download"
    | "upload"
    | "check"
    | "x"
    | "dot"
    | "pause"
    | "archive"
    | "alert"
    | "flask"
    | "search"
    | "eye"
    | "eye-off"
    | "file-text"
    | "rotate-ccw"
    | "chevron-down"
    | "trash";
  export let size = 15;
</script>

{#if name === "logo"}
  <svg class="brand-svg" width={size} height={size} viewBox="0 0 44 44" fill="none" aria-hidden="true">
    <path
      class="logo-arc"
      fill="currentColor"
      d="M 20.40 7.80 A 15.80 15.80 0 1 0 36.20 23.60 A 2.60 2.60 0 0 0 31.00 23.60 A 10.60 10.60 0 1 1 20.40 13.00 A 2.60 2.60 0 0 0 20.40 7.80 Z"
    />
    <g class="logo-sweep">
      <path
        fill="currentColor"
        d="M 20.40 17.60 A 6.00 6.00 0 1 0 20.40 29.60 A 6.00 6.00 0 1 0 20.40 17.60 Z M 21.88 25.08 L 35.98 10.98 L 33.02 8.02 L 18.92 22.12 Z M 34.50 4.60 A 4.90 4.90 0 1 0 34.50 14.40 A 4.90 4.90 0 1 0 34.50 4.60 Z"
      />
    </g>
  </svg>
{:else if name === "refresh"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M12.7 10.1A5.1 5.1 0 1 1 12.0 4.8"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <path
      d="M12.5 2.4V5.2H9.7"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "settings"}
  <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.25" stroke-linejoin="round" aria-hidden="true">
    <path d="M10.4 2h3.2l.6 2.5 1.6.7L18 3.9l2.1 2.1-1.3 2.2.7 1.6 2.5.6v3.2l-2.5.6-.7 1.6 1.3 2.2-2.1 2.1-2.2-1.3-1.6.7-.6 2.5h-3.2l-.6-2.5-1.6-.7L6 20.1 3.9 18l1.3-2.2-.7-1.6-2.5-.6v-3.2l2.5-.6.7-1.6L3.9 6 6 3.9l2.2 1.3 1.6-.7Z" />
    <circle cx="12" cy="12" r="3.4" />
  </svg>
{:else if name === "bell"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path d="M8 2a4 4 0 0 0-4 4c0 3-1.5 3.5-1.5 5.2h11C13.5 9.5 12 9 12 6a4 4 0 0 0-4-4ZM6.5 13.4a1.8 1.8 0 0 0 3 0" />
  </svg>
{:else if name === "globe"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
    <circle cx="8" cy="8" r="6.2" />
    <ellipse cx="8" cy="8" rx="2.7" ry="6.2" />
    <path d="M2 8h12" />
  </svg>
{:else if name === "activity"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path d="M1 8h3l2.2-5.8L10 14l2-6h3" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" stroke-linecap="round" />
  </svg>
{:else if name === "circle-check"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
    <circle cx="8" cy="8" r="5.9" />
    <path d="m5.5 8 1.7 1.7 3.5-3.5" stroke-linecap="round" stroke-linejoin="round" />
  </svg>
{:else if name === "plus"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M8 3.2V12.8M3.2 8H12.8"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "close"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M4.2 4.2L11.8 11.8M11.8 4.2L4.2 11.8"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "play"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M5.2 3.5L12.4 8L5.2 12.5V3.5Z"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "pause-bars"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M5.75 3.75V12.25M10.25 3.75V12.25"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
    />
  </svg>
{:else if name === "flask"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M6.2 2.5H9.8M6.8 2.5V6.1L3.7 11.7C3.3 12.4 3.8 13.3 4.6 13.3H11.4C12.2 13.3 12.7 12.4 12.3 11.7L9.2 6.1V2.5"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "folder"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M2.4 4.4C2.4 3.74 2.94 3.2 3.6 3.2H6.3L7.6 4.6H12.4C13.06 4.6 13.6 5.14 13.6 5.8V11.6C13.6 12.26 13.06 12.8 12.4 12.8H3.6C2.94 12.8 2.4 12.26 2.4 11.6V4.4Z"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "download"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M8 2.8V10.2M5.2 7.6L8 10.4L10.8 7.6M3 12.8H13"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "upload"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M8 10.4V3M5.2 5.6L8 2.8L10.8 5.6M3 12.8H13"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "check"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M3.6 8.3L6.6 11.2L12.5 5"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "x"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M4.5 4.5L11.5 11.5M11.5 4.5L4.5 11.5"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "dot"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="8" cy="8" r="3" fill="currentColor" />
  </svg>
{:else if name === "pause"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="8" cy="8" r="3.1" stroke="currentColor" stroke-width="1.5" />
  </svg>
{:else if name === "archive"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M2 2.8h12v3H2zM3 5.8v7.4h10V5.8M6.5 8.5h3"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
    />
  </svg>
{:else if name === "alert"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="8" cy="8" r="5.75" stroke="currentColor" stroke-width="1.5" />
    <path
      d="M8 5.1V8.4M8 10.75H8.01"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
    />
  </svg>
{:else if name === "search"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <circle cx="7.1" cy="7.1" r="4.3" stroke="currentColor" stroke-width="1.5" />
    <path
      d="M10.4 10.4L13.3 13.3"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
    />
  </svg>
{:else if name === "eye"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M1.8 8C3.2 5.3 5.4 4 8 4C10.6 4 12.8 5.3 14.2 8C12.8 10.7 10.6 12 8 12C5.4 12 3.2 10.7 1.8 8Z"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <circle cx="8" cy="8" r="1.8" stroke="currentColor" stroke-width="1.5" />
  </svg>
{:else if name === "eye-off"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M2.5 2.5L13.5 13.5M6.6 4.2C7.05 4.07 7.52 4 8 4C10.6 4 12.8 5.3 14.2 8C13.6 9.15 12.8 10.1 11.8 10.75M9.5 11.8C9.02 11.93 8.52 12 8 12C5.4 12 3.2 10.7 1.8 8C2.4 6.85 3.2 5.9 4.2 5.25"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "file-text"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M4.2 2.4H9.4L12.4 5.4V12.4C12.4 13.06 11.86 13.6 11.2 13.6H4.2C3.54 13.6 3 13.06 3 12.4V3.6C3 2.94 3.54 2.4 4.2 2.4Z"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <path
      d="M5.5 8.2H10.1M5.5 10.7H8.5"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
    />
  </svg>
{:else if name === "rotate-ccw"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M3.3 5.9A5.1 5.1 0 1 1 4.0 11.2"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
    <path
      d="M3.5 3.1V5.9H6.3"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "chevron-down"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M4.2 6.2L8 10L11.8 6.2"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{:else if name === "trash"}
  <svg width={size} height={size} viewBox="0 0 16 16" fill="none" aria-hidden="true">
    <path
      d="M3 4.5H13M6.2 4.5V3.1C6.2 2.77 6.47 2.5 6.8 2.5H9.2C9.53 2.5 9.8 2.77 9.8 3.1V4.5M4.5 4.5L5 12.4C5.04 13.02 5.55 13.5 6.17 13.5H9.83C10.45 13.5 10.96 13.02 11 12.4L11.5 4.5"
      stroke="currentColor"
      stroke-width="1.5"
      stroke-linecap="round"
      stroke-linejoin="round"
    />
  </svg>
{/if}
