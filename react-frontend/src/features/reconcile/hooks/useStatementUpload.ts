import { useState } from 'react';
import { toast } from '@/utils';
import type { useStatementList } from './useStatements';

const MAX_BYTES = 20 * 1024 * 1024;

/** The files staged for upload, with the account and password they go with. */
export function useStatementUpload({
  initialAccountId,
  upload,
  onWatch,
}: {
  initialAccountId: string;
  upload: ReturnType<typeof useStatementList>['upload'];
  /** Opens the statement when just one was uploaded. */
  onWatch: (statementId: string) => void;
}) {
  const [accountId, setAccountId] = useState(initialAccountId);
  const [password, setPassword] = useState('');
  const [files, setFiles] = useState<File[]>([]);
  const [uploading, setUploading] = useState(false);

  const add = (list: FileList | null) => {
    if (!list) return;
    const picked = Array.from(list);
    const bad = picked.find((f) => !/\.(pdf|csv)$/i.test(f.name));
    if (bad) {
      toast.error('Only PDFs and CSVs can be uploaded', { description: `${bad.name} is neither.` });
      return;
    }
    const big = picked.find((f) => f.size > MAX_BYTES);
    if (big) {
      toast.error('File too large', { description: `${big.name} is larger than 20 MB.` });
      return;
    }
    setFiles((prev) => [...prev, ...picked.filter((f) => !prev.some((p) => p.name === f.name && p.size === f.size))]);
  };

  const submit = async () => {
    if (!files.length) return;
    setUploading(true);
    try {
      const results = await upload(files, accountId, password);
      for (const r of results) {
        if (!r.ok) toast.error(`Couldn't upload ${r.fileName}`, { description: r.message });
        else if (r.message) toast.info(r.fileName, { description: r.message });
      }
      const queued = results.filter((r) => r.ok && !r.message).length;
      if (queued) {
        toast.success(queued === 1 ? 'Statement uploaded' : `${queued} statements uploaded`, {
          description: 'Reading the pages now. You can leave this screen.',
        });
      }
      // keep failed files staged so a password can be added and resubmitted
      setFiles((prev) => prev.filter((f) => results.some((r) => r.fileName === f.name && !r.ok)));
      if (results.every((r) => r.ok)) setPassword('');
      // one statement: go and watch it; several: stay on the list
      if (results.length === 1 && results[0].ok && results[0].importId) onWatch(results[0].importId);
    } finally {
      setUploading(false);
    }
  };

  return {
    accountId,
    setAccountId,
    password,
    setPassword,
    files,
    add,
    remove: (file: File) => setFiles((prev) => prev.filter((f) => f !== file)),
    clear: () => {
      setFiles([]);
      setPassword('');
    },
    uploading,
    submit,
  };
}

export type StatementUpload = ReturnType<typeof useStatementUpload>;
