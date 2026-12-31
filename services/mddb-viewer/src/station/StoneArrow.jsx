const ARROW = 'M30 -30L4 -4M4 -4h11M4 -4v-11';

/** Points at a possible stone from the upper right. `x` and `y` are where it lies and `gap` how far off the arrow ends. */
export default function StoneArrow({ x, y, gap = 0, color }) {
  return (
    <g data-stone="" transform={`translate(${x + gap} ${y - gap})`} fill="none" strokeLinecap="round" strokeLinejoin="round">
      <path d={ARROW} stroke="black" strokeOpacity="0.7" strokeWidth="6.5" />
      <path d={ARROW} stroke={color} strokeWidth="3" />
    </g>
  );
}
