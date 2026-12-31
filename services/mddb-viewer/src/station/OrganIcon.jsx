import { Box } from 'lucide-react';

/** Outlines as they lie in a coronal image, the patient's right on the left. */
const SHAPES = {
  'left kidney': 'M13 3c4.500.500 6.500 5 6 10-.500 4.500-3 8-6 8-3.200 0-4.500-2.800-3.200-5.200.900-1.700 1.900-2.300 1.900-3.800s-1.500-2.100-2-3.800C9 5.300 10.500 2.800 13 3Z',
  'right kidney': 'M11 3C6.500 3.500 4.500 8 5 13c.500 4.500 3 8 6 8 3.200 0 4.500-2.800 3.200-5.200-.900-1.700-1.900-2.300-1.900-3.800s1.500-2.100 2-3.800C15 5.300 13.500 2.800 11 3Z',
  spleen: 'M9 3.500c5-.500 10 4 10 10 0 4-2 7-4.500 7-2.200 0-2.300-2.600-4-4.500C8.700 14 5.500 13 5 9.500 4.600 6.500 6.300 3.800 9 3.500Z',
  liver: 'M3 8.500C4 5.500 8 4 12 4.500c4.500.500 8 1 9.500 2.500-1 2.500-4 3.500-6.500 5-3 1.800-4.500 6.500-8 7.500C4 20.300 2 14 3 8.500ZM12 4.500c.300 2.500.500 5 .300 8.700',
  gallbladder: 'M14.500 2.500c.300 2-.700 3.300-2 4.700C9 10.500 6.500 13 7 16.500c.400 3 3 4.800 5.700 4.500 3.300-.400 5-3.200 4.300-6.700-.500-2.800-1.800-4.800-1-7.300.400-1.300.900-2.500.500-4.200',
};

/** The shape of an organ, or a box for any other label. */
export default function OrganIcon({ label, color, className = 'h-6 w-6' }) {
  const shape = SHAPES[label.toLowerCase()];
  if (!shape) return <Box aria-hidden="true" className={`shrink-0 ${className}`} style={{ color }} strokeWidth={1.5} />;
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" className={`shrink-0 ${className}`} style={{ color }} fill="currentColor" fillOpacity="0.25" stroke="currentColor" strokeWidth="1.5" strokeLinejoin="round">
      <path d={shape} />
    </svg>
  );
}
