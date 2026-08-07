#include "KernelClient.hpp"

#include <cstring>
#include <iostream>

int sample_post(void*, const char* url, const char*, const char* body,
                char* response, unsigned long capacity) {
    const char* result =
        "{\"sample\":true,\"note\":\"Replace sample_post with a real HTTPS transport.\"}";
    if (std::strlen(result) + 1 > capacity) {
        return 500;
    }
    std::memcpy(response, result, std::strlen(result) + 1);
    std::cout << "Would POST " << url << " with " << body << '\n';
    return 200;
}

int main() {
    kernel_client raw{"http://127.0.0.1:8088", "", sample_post, nullptr};
    ai_development_kernel::KernelClient client(raw);
    std::cout << client.taskContext(R"({"taskId":"native-host-pilot"})") << '\n';
    return 0;
}
