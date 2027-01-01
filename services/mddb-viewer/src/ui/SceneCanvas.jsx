/** The canvas of a 3D view, which is turned with the mouse and the keys. Role and name come with the rest. */
export default function SceneCanvas({ canvasRef, ...rest }) {
  return <canvas ref={canvasRef} {...rest} className="absolute inset-0 h-full w-full cursor-grab touch-none focus-visible:outline-2 focus-visible:-outline-offset-3 focus-visible:outline-mark active:cursor-grabbing" />;
}
