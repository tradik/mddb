import { useVoxelValue, voxelValueText } from '@panel/lib/use-voxel-value';

/** The stored value at the crosshair of the active pane. */
export default function CrosshairValue({ collection, seriesKey, voxel }) {
  return <p className="text-mark">{voxelValueText(useVoxelValue(collection, seriesKey, voxel))}</p>;
}
