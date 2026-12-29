import { useMessage, type MessageReactive } from "naive-ui";

// Share one short-lived success notification across route changes.
// Errors and warnings keep their independent lifetimes.
let current: MessageReactive | undefined;
let timer: number | undefined;
export function useSuccess() {
  const messages = useMessage();
  return (text: string) => {
    window.clearTimeout(timer);
    if (current) current.content = text;
    else current = messages.success(text, { duration: 0 });
    timer = window.setTimeout(() => {
      current?.destroy();
      current = undefined;
    }, 1600);
  };
}
