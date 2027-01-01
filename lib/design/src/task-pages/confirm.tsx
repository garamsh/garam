import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "../ui/alert-dialog";

// What is asked once before something there is no way back from.
export function Confirm({
  open,
  close,
  title,
  about,
  no,
  yes,
  run,
}: {
  open: boolean;
  close: () => void;
  title: string;
  about: string;
  no: string;
  yes: string;
  run: () => void;
}) {
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && close()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          {/* One line of the words to each line: balancing them beside a line
              break leaves a narrow column in WebKit. */}
          <AlertDialogDescription className="whitespace-pre-line text-wrap md:text-wrap">
            {about}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{no}</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={run}>
            {yes}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
