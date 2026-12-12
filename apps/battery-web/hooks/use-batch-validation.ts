import { useMutation } from "@tanstack/react-query";
import { validateBatchCreation } from "@/lib/api/batches";

export function useBatchValidation() {
  return useMutation({ mutationFn: validateBatchCreation });
}
