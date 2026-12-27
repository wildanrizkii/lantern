import {
  Ban,
  CheckCheck,
  Info,
  Loader2,
  TriangleAlert,
  X,
} from "lucide-react";
import { Toaster as Sonner, type ToasterProps } from "sonner";

export function Toaster({
  closeButton = true,
  position = "bottom-right",
  ...props
}: ToasterProps) {
  return (
    <Sonner
      position={position}
      closeButton={closeButton}
      className="toaster group"
      icons={{
        success: <CheckCheck aria-hidden="true" className="h-4 w-4" />,
        info: <Info aria-hidden="true" className="h-4 w-4" />,
        warning: <TriangleAlert aria-hidden="true" className="h-4 w-4" />,
        error: <Ban aria-hidden="true" className="h-4 w-4" />,
        loading: <Loader2 aria-hidden="true" className="h-4 w-4 animate-spin" />,
        close: <X aria-hidden="true" className="h-4 w-4" />,
      }}
      toastOptions={{
        classNames: {
          toast: "cn-toast",
          content: "cn-toast-content",
          title: "cn-toast-title",
          description: "cn-toast-description",
          icon: "cn-toast-icon",
          closeButton: "cn-toast-close",
          default: "cn-toast-default",
          info: "cn-toast-info",
          success: "cn-toast-success",
          warning: "cn-toast-warning",
          error: "cn-toast-error",
          loading: "cn-toast-loading",
        },
      }}
      {...props}
    />
  );
}
