using AiDevelopmentKernel.Sdk;

var url = Environment.GetEnvironmentVariable("AI_KERNEL_URL") ?? "http://127.0.0.1:8088";
using var document = await new KernelClient(url).AssetSourcesAsync();
Console.WriteLine(document.RootElement.ToString());
