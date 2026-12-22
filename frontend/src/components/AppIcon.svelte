<script lang="ts">
  // The LeGaJ icon (R44, R76): the J with the sunrise inside it, on the
  // tile, which turns from LeGaJ Blue to the quieter dark tile in dark mode.
  // Drawn from build/appicon.svg; decorative beside the wordmark.
</script>

<svg class="icon" viewBox="0 0 256 256" aria-hidden="true" focusable="false">
  <rect class="tile" width="256" height="256" rx="56" />
  <g transform="translate(6 13)">
    <path class="mark" d="M182 52V166Q182 178 170 178H74Q62 178 62 166V134" />
    <path class="sun" d="M84 172A38 38 0 0 1 160 172Z" />
    <path class="rays" d="M122 122V106M157.4 136.6L168.7 125.3M86.6 136.6L75.3 125.3" />
  </g>
</svg>

<style>
  .icon {
    flex: none;
    width: 1.9rem;
    height: 1.9rem;
  }
  .tile {
    fill: var(--tile);
  }
  .mark {
    fill: none;
    stroke: var(--on-tile);
    stroke-width: 12;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .sun {
    fill: var(--sun);
  }
  .rays {
    fill: none;
    stroke: var(--on-tile);
    stroke-opacity: 0.85;
    stroke-width: 6;
    stroke-linecap: round;
  }
</style>
