import { CopyButton } from "@/components/copy-button";

/** A command shown in full, with a copy button. Only long addresses may break. */
export function CommandLine({ command }: { command: string }) {
  return (
    <div className="flex items-start rounded-xl bg-raised pr-1 pl-4">
      <pre className="terminal min-w-0 flex-1 py-3 whitespace-pre-wrap [overflow-wrap:anywhere]">
        {command}
      </pre>
      <CopyButton text={command} label="Copy command" />
    </div>
  );
}
