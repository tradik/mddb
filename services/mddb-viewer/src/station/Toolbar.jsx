import { Bone, Brain, CircleQuestionMark, ClipboardList, Columns2, Contrast, Grid2x2, IdCard, Image, Layers2, LayoutPanelLeft, Person, RotateCcw, Square, SunMoon, Wind } from 'lucide-react';
import { PLANES } from '@panel/lib/plane-geometry';
import { LAYOUTS } from '../lib/layouts';
import { TOOLS } from '../lib/tools';
import { windowOf } from '../lib/window-presets';
import IconButton from '../ui/IconButton';
import ModeSwitch from './ModeSwitch';
import { button, icon } from '../ui/styles';

const LAYOUT_ICONS = { single: Square, wide: LayoutPanelLeft, grid: Grid2x2 };
const PRESET_ICONS = { 'Soft tissue': Person, Lung: Wind, Bone, Brain, 'As stored': Image };
const NO_OTHER = 'There is no second series with images to compare with.';

function Group({ label, children }) {
  return <fieldset aria-label={label} className="flex items-center gap-0.5 border-r border-line pr-2 last:border-0">{children}</fieldset>;
}

/** The values of a preset, where it has some, and its key. */
function presetTitle({ width, center }, key) {
  const values = width ? `Centre ${center}, width ${width}. ` : '';
  return `${values}Key ${key}`;
}

/** The planes to choose from while not all of them are on screen. */
function PlaneChoice({ station }) {
  if (station.isFlat || (station.layout === 'grid' && station.mode !== 'beside')) return null;
  return (
    <Group label="Plane">
      {Object.entries(PLANES).map(([id, { label, color }]) => (
        <button key={id} type="button" aria-pressed={station.plane === id} onClick={() => station.setPlane(id)}
          className="flex min-h-8 items-center gap-1.5 rounded-sm px-2 text-sm text-ink-soft hover:bg-lifted hover:text-ink focus-visible:outline-2 focus-visible:outline-mark aria-pressed:bg-lifted aria-pressed:text-ink">
          <span aria-hidden="true" className="h-2.5 w-2.5 rounded-full" style={{ backgroundColor: color }} />{label}
        </button>
      ))}
    </Group>
  );
}

/** The tools of the station, in groups. */
export default function Toolbar({ station, presets, onHelp, onResults, onCard }) {
  const { viewer, mode, tool, counterpart, overTime } = station;
  const isActive = (preset) => preset.center === viewer.window.center && preset.width === viewer.window.width;
  return (
    <div role="toolbar" aria-label="Tools" className="flex flex-wrap items-center gap-2">
      <ModeSwitch station={station} />
      <Group label="Mouse tool">
        {TOOLS.map(({ id, label, key, icon: Icon }) => (
          <IconButton key={id} icon={Icon} label={label} shortcut={key.toUpperCase()} aria-pressed={tool === id} onClick={() => station.setTool(id)} />
        ))}
      </Group>
      <Group label="Window presets">
        {presets.map((preset, i) => {
          const Icon = PRESET_ICONS[preset.name] ?? Contrast;
          return (
            <button key={preset.name} type="button" aria-pressed={isActive(preset)} aria-keyshortcuts={String(i + 1)} title={presetTitle(preset, i + 1)}
              onClick={() => viewer.setWindow(windowOf(preset))}
              className="flex min-h-8 items-center gap-1.5 rounded-sm px-2 text-sm text-ink-soft hover:bg-lifted hover:text-ink focus-visible:outline-2 focus-visible:outline-mark aria-pressed:bg-mark aria-pressed:text-black">
              <Icon {...icon} />{preset.name}
            </button>
          );
        })}
      </Group>
      <Group label="Image">
        <IconButton icon={SunMoon} label="Invert black and white" shortcut="I" aria-pressed={station.isInverted} onClick={() => station.setInverted(!station.isInverted)} />
        <IconButton icon={RotateCcw} label="Reset zoom, position and window" shortcut="R" onClick={station.reset} />
      </Group>
      <Group label="Layout">
        {Object.entries(LAYOUTS).map(([id, label]) => (
          <IconButton key={id} icon={LAYOUT_ICONS[id]} label={label} disabled={station.isFlat && id !== 'single'} aria-pressed={!overTime.isOpen && mode !== 'beside' && (station.isFlat ? 'single' : station.layout) === id} onClick={() => station.setLayout(id)} />
        ))}
      </Group>
      <PlaneChoice station={station} />
      <Group label="Two studies">
        <IconButton icon={Columns2} label="Two dates side by side" hint={counterpart ? undefined : NO_OTHER} disabled={!counterpart} aria-pressed={!overTime.isOpen && mode === 'beside'} onClick={() => station.toggleCompare(false)} />
        <IconButton icon={Layers2} label="Lay one date over the other" hint={counterpart ? undefined : NO_OTHER} disabled={!counterpart} aria-pressed={!overTime.isOpen && mode === 'fusion'} onClick={() => station.toggleCompare(true)} />
      </Group>
      <button type="button" className={button} onClick={onResults}><ClipboardList {...icon} /> Results</button>
      {(station.card.events || station.facts.isOn) && <button type="button" className={button} onClick={onCard}><IdCard {...icon} /> Patient card</button>}
      <IconButton icon={CircleQuestionMark} label="Mouse and keys" shortcut="?" onClick={onHelp} />
    </div>
  );
}
