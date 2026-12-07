<script context="module" lang="ts">
  // Each instance needs its own gradient id: a page shows the logo more than once.
  let next = 0;
</script>

<script lang="ts">
  // The gitbox logo on its rounded tile, the same art as the app icon
  // (assets/appicon.svg). The top bar, the onboarding card and the remote
  // hosts preview share it; each caller sizes it through the class it passes.
  // The tile's gradient comes from --logo-tile-from / --logo-tile-to, set per
  // theme in style.css: the app icon's colours pulled a little toward the
  // window chrome, so the tile sits calmly in both themes.
  let className = '';
  export { className as class };
  const id = `logo-tile-${next++}`;
</script>

<svg class={className} viewBox="0 0 512 512" xmlns="http://www.w3.org/2000/svg">
  <defs>
    <linearGradient id={id} x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" style="stop-color: var(--logo-tile-from)" />
      <stop offset="1" style="stop-color: var(--logo-tile-to)" />
    </linearGradient>
  </defs>
  <rect width="512" height="512" rx="120" fill="url(#{id})" />
  <g transform="translate(256 256) scale(0.95) translate(-256.5 -250)">
    <g transform="matrix(0.8387, 0, 0, 0.8387, 52.2, 40.2)">
      <path d="M 119.8 265.6 L 146.7 265.6 C 146.7 265.6 162.5 310.9 163.8 314 L 145.6 332.8 L 166.3 355.6 L 185.6 336.4 C 184.8 337.4 234.4 356.6 234.4 356.6 L 234.7 387.9 L 265.4 389.3 L 265 356.9 L 313.8 336.4 L 339.9 361.9 L 362.3 340.8 L 336.6 314.1 L 354.1 265.4 L 394.2 265.1 L 393.6 234.4 L 353.7 234.5 C 352.8 232.1 336 185.5 336 185.5 L 360.4 160.9 L 337.3 140.2 L 313.1 163.3 C 313.1 163.3 266 143.4 266 143.4 L 265.8 114.7 L 234.6 116.1 L 234.2 143.2 L 186.3 163.1 L 168.7 146.2 L 147.5 168.7 L 163.4 185.5 L 146.6 234.5 L 120.4 234.4 M 210.5 187.1 L 256.6 234.5 C 256.6 234.5 320.4 234.4 320.6 234.2 C 320.7 234.1 306.2 194 306.2 194 C 306.2 194 250.1 170.3 249.7 170.3 M 188 210.5 C 187.6 210.8 174.1 248.7 174.1 249.5 C 174.1 250.2 188 289.4 188.7 289.4 C 189.6 289.4 227.3 250.8 227.3 249.8 C 227.3 248.6 188.7 210 188 210.5 M 257.3 265.5 C 256.2 265.6 249.8 271.8 232.9 288.9 C 220.3 301.7 210.2 312.3 210.3 312.5 C 210.4 312.7 212.1 313.5 214 314.4 C 215.9 315.2 220.7 317.3 224.8 319.1 C 241.8 326.6 249 329.6 249.7 329.6 C 250.5 329.6 253 328.6 267.2 322.5 C 272.8 320.1 283.2 315.7 300.7 308.4 L 306.3 306 L 308.7 299.5 C 310 296 311.9 291 312.8 288.5 C 313.7 286 316 279.9 317.8 274.9 C 319.7 269.9 321.1 265.8 321 265.7 C 320.8 265.4 259.3 265.2 257.3 265.5" fill="#fff" fill-rule="evenodd" />
      <g>
        <rect x="389.9" y="234.2" width="88.3" height="31.5" fill="#fff" />
        <rect x="145.5" y="578.7" width="57.3" height="31.5" fill="#fff" transform="translate(174.2 594.5) matrix(0.7071, -0.7071, 0.7071, 0.7071, -37.6, -231.1) translate(-174.2 -594.5)" />
        <rect x="268.1" y="574.3" width="50.7" height="31" fill="#fff" transform="translate(152.1 305.7) matrix(0.7071, 0.7071, -0.7071, 0.7071, 89.7, -467.1) translate(-152.1 -305.7)" />
        <g transform="matrix(1.9293, 0, 0, 1.9293, -169.7, -230.1)">
          <rect x="167.5" y="297.7" width="31.7" height="16.1" fill="#fff" transform="translate(183.3 305.7) matrix(0.7071, 0.7071, -0.7071, 0.7071, 97.7, 6.752) translate(-183.3 -305.7)" />
          <ellipse cx="298.2" cy="330.1" rx="18.2" ry="18.2" fill="#fff" />
        </g>
        <g transform="translate(290.2 321.9) matrix(0, 1.9293, -1.9293, 0, -117.6, 162.1) translate(-290.2 -321.9)">
          <path d="M 234.1 304 L 295.9 303.8 L 295.9 319.9 L 240.6 320.1 L 236.2 324.1 L 225.1 312.9 L 234.1 304 Z" fill="#fff" transform="translate(260.5 314) matrix(0.7071, 0.7071, -0.7071, 0.7071, 4.2061, -14.4) translate(-260.5 -314)" />
          <ellipse cx="298.2" cy="330.1" rx="18.2" ry="18.2" fill="#fff" />
        </g>
        <g transform="translate(290.2 321.9) matrix(-1.3642, 1.3642, -1.3642, -1.3642, -225.3, -72.6) translate(-290.2 -321.9)">
          <rect x="167.5" y="297.7" width="31.7" height="16.1" fill="#fff" transform="translate(183.3 305.7) matrix(0.7071, 0.7071, -0.7071, 0.7071, 97.7, 6.752) translate(-183.3 -305.7)" />
          <ellipse cx="298.2" cy="330.1" rx="18.2" ry="18.2" fill="#fff" />
        </g>
        <g transform="translate(290.2 321.9) matrix(-1.9293, 0, 0, -1.9293, -96.5, -305.3) translate(-290.2 -321.9)">
          <path d="M 157.7 296.6 L 199.2 297.7 L 199.2 313.7 L 151.5 313.7 L 133.6 295.9 L 145 284.6 L 157.7 296.6 Z" fill="#fff" transform="translate(166.4 299.2) matrix(0.7071, 0.7071, -0.7071, 0.7071, 107.2, -3.3257) translate(-166.4 -299.2)" />
          <ellipse cx="298.2" cy="330.1" rx="18.2" ry="18.2" fill="#fff" />
        </g>
        <g transform="translate(290.2 321.9) matrix(0, -1.9293, 1.9293, 0, 97.6, -210.8) translate(-290.2 -321.9)">
          <rect x="299.2" y="297.7" width="56.6" height="16.1" fill="#fff" transform="translate(327.5 305.7) matrix(0.7071, 0.7071, -0.7071, 0.7071, -37.7, 15.6) translate(-327.5 -305.7)" />
          <ellipse cx="319.8" cy="350.7" rx="18.2" ry="18.2" fill="#fff" />
        </g>
      </g>
    </g>
  </g>
</svg>
