export type Source = { file: File; path: string };

export async function droppedFiles(transfer: DataTransfer): Promise<Source[]> {
  const items = Array.from(transfer.items).filter(
    (item) => item.kind === "file",
  );
  if (items.length !== 1) throw new Error("choose");
  const root = items[0].webkitGetAsEntry?.();
  if (!root?.isDirectory) {
    const file = items[0].getAsFile();
    if (file && /\.(html?|zip)$/i.test(file.name))
      return [{ file, path: file.name }];
    throw new Error("readFolder");
  }
  const result: Source[] = [];
  let count = 0;
  async function read(entry: FileSystemEntry, depth: number) {
    if (++count > 2000 || depth > 32) throw new Error("depth");
    if (entry.isFile) {
      const file = await new Promise<File>((resolve, reject) =>
        (entry as FileSystemFileEntry).file(resolve, reject),
      );
      result.push({ file, path: entry.fullPath.slice(1) });
      return;
    }
    const reader = (entry as FileSystemDirectoryEntry).createReader();
    while (true) {
      const batch = await new Promise<FileSystemEntry[]>((resolve, reject) =>
        reader.readEntries(resolve, reject),
      );
      if (!batch.length) return;
      for (const child of batch) await read(child, depth + 1);
    }
  }
  await read(root, 1);
  if (!result.length) throw new Error("emptyFolder");
  return result;
}
