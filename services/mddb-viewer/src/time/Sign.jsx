/** The sign of a date, around 0 0 of an SVG: dark below, so that it shows on any image. */
export default function Sign({ sign, color }) {
  return (
    <>
      <path d={sign.path} fill="none" stroke="black" strokeWidth="5" strokeOpacity="0.7" />
      <path d={sign.path} fill="none" stroke={color} strokeWidth="2.25" />
    </>
  );
}
