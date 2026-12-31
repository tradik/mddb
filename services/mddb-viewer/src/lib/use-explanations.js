import { useEffect, useState } from 'react';
import mddbClient from '@panel/lib/mddb-client';
import { useLatest } from '@panel/lib/use-latest';

/**
 * The explanations of the study with the key `study`, the newest first.
 * `create(request)` has a draft written and `approve(draft, text)` stores the
 * text as edited beside it; both resolve with the explanation. `edits` keeps
 * texts that are being edited, and `notIncluded` the keys of confirmed findings
 * the model was not told of, both by the key of the draft.
 */
export function useExplanations({ collection, study }) {
  const { data, error, run } = useLatest();
  const [changed, setChanged] = useState([]);
  const [edits, setEdits] = useState({});
  const [notIncluded, setNotIncluded] = useState({});
  useEffect(() => {
    void run((signal) => mddbClient.getDicomExplanations({ collection, key: study }, { signal }));
  }, [run, collection, study]);

  const keep = ({ explanation, notIncluded: left = [] }) => {
    setNotIncluded((all) => ({ ...all, [explanation.key]: left }));
    setChanged((all) => [...all.filter(({ key }) => key !== explanation.key), explanation]);
    return explanation;
  };
  const stored = (data ?? []).filter(({ key }) => !changed.some((item) => item.key === key));
  return {
    items: [...stored, ...changed].toSorted((a, b) => (b.approvedAt ?? b.createdAt) - (a.approvedAt ?? a.createdAt)),
    isLoaded: data !== null,
    error,
    edits,
    notIncluded,
    edit: (key, text) => setEdits((all) => ({ ...all, [key]: text })),
    create: async (request, signal) => keep(await mddbClient.explainDicom({ collection, key: study, ...request }, { signal })),
    approve: async ({ key }, text) => keep(await mddbClient.approveDicomExplanation({ collection, key, text })),
  };
}
