import dev.aidevelopmentkernel.sdk.KernelClient;

public final class AssetSourcesExample {
  public static void main(String[] args) throws Exception {
    String url = System.getenv().getOrDefault("AI_KERNEL_URL", "http://127.0.0.1:8088");
    System.out.println(new KernelClient(url).assetSources());
  }
}
