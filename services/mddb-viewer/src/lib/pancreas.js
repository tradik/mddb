/** The thickness and the density of the pancreas, measured on its body and tail. */
import { changeText, measured } from './measurement-error';

/** `[name, text]` of what was measured; the spleen only when it has an outline. */
export function pancreasFacts({ bodyThicknessMm, tailThicknessMm, meanHu, spleenMeanHu, pancreasMinusSpleenHu, uncertainty = {} }) {
  return [
    ['Thickness of the body', measured(bodyThicknessMm, 'mm', uncertainty.bodyThicknessMm)],
    ['Thickness of the tail', measured(tailThicknessMm, 'mm', uncertainty.tailThicknessMm)],
    ['Mean density', measured(meanHu, 'HU', uncertainty.meanHu)],
    ...(spleenMeanHu === undefined ? [] : [
      ['Spleen', measured(spleenMeanHu, 'HU', uncertainty.spleenMeanHu)],
      ['Pancreas minus spleen', changeText(pancreasMinusSpleenHu, 'HU', { uncertainty: uncertainty.pancreasMinusSpleenHu })],
    ]),
  ];
}
