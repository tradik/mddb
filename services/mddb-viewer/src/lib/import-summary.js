/** What several uploads of one import stored, as one answer. */
const REASONS = 'the server gave no reason';

export function mergedAnswer(answers) {
  const sum = (field) => answers.reduce((total, answer) => total + (answer[field] ?? 0), 0);
  // A series can arrive in parts. The last answer counts all of its slices.
  const series = new Map(answers.flatMap(({ studies = [] }) => studies.flatMap((study) => study.series.map((item) => [item.key, { ...item, studyKey: study.key }]))));
  return { skipped: sum('skipped'), series: [...series.values()], problems: answers.flatMap(({ problems = [] }) => problems.map(({ message }) => message)) };
}

const isStored = ({ hasPixels, importState }) => hasPixels && importState === 'complete';

/** `{ complete, others, problems, best }`: `others` with a `why`, equal problems counted, and the series to open first. */
export function summaryOf({ series, problems }) {
  const complete = series.filter(isStored);
  const counts = new Map();
  for (const message of problems) counts.set(message, (counts.get(message) ?? 0) + 1);
  return {
    complete,
    others: series.filter((item) => !isStored(item)).map((item) => ({ ...item, why: item.error ?? item.reason ?? REASONS })),
    problems: [...counts].map(([message, count]) => ({ message, count })),
    best: complete.toSorted((a, b) => b.sliceCount - a.sliceCount)[0],
  };
}
