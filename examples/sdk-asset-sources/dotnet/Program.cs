using AiDevelopmentKernel.Sdk;

var url = Environment.GetEnvironmentVariable("AI_KERNEL_URL") ?? "http://127.0.0.1:8088";
var taskId = Environment.GetEnvironmentVariable("AI_KERNEL_TASK_ID");
using var document = string.IsNullOrWhiteSpace(taskId)
    ? await new KernelClient(url).AssetSourcesAsync()
    : await new KernelClient(url).TaskContextAsync(new { taskId });
Console.WriteLine(document.RootElement.ToString());
