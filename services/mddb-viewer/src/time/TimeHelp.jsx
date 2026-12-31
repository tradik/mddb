import { isApproximate, placementText } from '../lib/registration';
import Dialog from '../ui/Dialog';
import { primary } from '../ui/styles';

/** What the view does to the images, and what it cannot say. */
export default function TimeHelp({ overTime: { referenceDate, grid, isDense, dates, regions, label }, onClose }) {
  const placed = dates.map(({ key, date }) => ({ date, placement: regions[key]?.placement })).filter(({ placement }) => placement);
  const texts = placed.map(({ date, placement }) => ({ date, text: placementText(placement, label) })).filter(({ text }) => text);
  return (
    <Dialog title="How to read this view" onClose={onClose}>
      <div className="space-y-3 text-sm">
        <p>
          All dates are laid onto one study{referenceDate && ` (${referenceDate})`}. The server turns and moves the organ of every other date until its outline fits. Its size is not changed.
          {placed.some(({ placement }) => isApproximate(placement)) && ' A date marked as approximate could not be registered on the organ. It is moved but not turned, and the same point can lie in different tissue.'}
        </p>
        {texts.length > 0 && <ul className="list-disc pl-5">{texts.map(({ date, text }) => <li key={date}><span className="font-mono">{date}</span>: {text}</li>)}</ul>}
        <p>“Within 5 mm” gives the mean and the highest value around the crosshair on each date. It is read from the grid below, which evens out small dense spots, so it is lower than the density the review measures in the original images.</p>
        <p>0 mm is the middle of the organ, or the place you clicked where no organ is near. One slider moves the cut through all dates, and the offset says how far it is from there.</p>
        {grid && <p>The images are cut from a grid with a step of {Math.round(grid.step * 10) / 10} mm. Finer details are in the original images, which “Back to the images” shows. {isDense ? 'Values are shown in steps of 8 HU, up to 1924 HU.' : 'Values below −206 HU and above 306 HU are shown as these limits. For kidneys and the gallbladder the window “Dense foci” reads the images again, up to 1924 HU.'}</p>}
        <p>In axial and coronal images the patient’s left (L) is on the right. In sagittal images the front (A) is on the left.</p>
        <p>The coloured lines are the outlines stored for each date. Each date has a sign of its own for suspicious areas and dense foci. The signs have one size, whatever the size of the area. An arrow points at a possible stone. In 3D a dense focus is also a ball with the volume of the focus.</p>
      </div>
      <button type="button" autoFocus className={`${primary} mt-5`} onClick={onClose}>Close</button>
    </Dialog>
  );
}
