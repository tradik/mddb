/**
 * The outline of a surface where a plane cuts it, as the `d` of an SVG path.
 * The mesh is in metres and the path in millimetres along the sides of the cut
 * (see region-planes).
 */
export function cutPath({ positions, indices }, { through, across, down, downSign }, mm) {
  const at = (vertex, axis) => positions[3 * vertex + axis] * 1000;
  // A vertex exactly on the plane counts as above it, so no triangle is cut in one point.
  const depth = (vertex) => at(vertex, through) - mm;
  let path = '';
  for (let i = 0; i < indices.length; i += 3) {
    const corners = [indices[i], indices[i + 1], indices[i + 2]];
    const depths = corners.map(depth);
    const above = depths.map((value) => value >= 0);
    if (above[0] === above[1] && above[1] === above[2]) continue;
    let command = 'M';
    for (let k = 0; k < 3; k += 1) {
      const next = (k + 1) % 3;
      if (above[k] === above[next]) continue;
      const share = depths[k] / (depths[k] - depths[next]);
      const place = (axis) => at(corners[k], axis) + share * (at(corners[next], axis) - at(corners[k], axis));
      path += `${command}${place(across).toFixed(2)} ${(downSign * place(down)).toFixed(2)}`;
      command = 'L';
    }
  }
  return path;
}
