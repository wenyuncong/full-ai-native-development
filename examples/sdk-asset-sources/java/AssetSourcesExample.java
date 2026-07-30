import dev.aidevelopmentkernel.sdk.KernelClient;

public final class AssetSourcesExample {
  public static void main(String[] args) throws Exception {
    String url = System.getenv().getOrDefault("AI_KERNEL_URL", "http://127.0.0.1:8088");
    String taskId = System.getenv().getOrDefault("AI_KERNEL_TASK_ID", "");
    KernelClient client = new KernelClient(url);
    if (!taskId.isBlank()) {
      System.out.println(client.taskContext("{\"taskId\":\"" + taskId + "\"}"));
      return;
    }
    System.out.println(client.assetSources());
  }
}
