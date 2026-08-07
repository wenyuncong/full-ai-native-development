#pragma once

#include "../c/kernel_client.h"

#include <stdexcept>
#include <string>
#include <vector>

namespace ai_development_kernel {

class KernelClient {
public:
    explicit KernelClient(kernel_client client) : client_(client) {}

    std::string executeCommand(const std::string& envelope) const {
        return post(kernel_execute_command, envelope);
    }

    std::string taskContext(const std::string& request) const {
        return post(kernel_task_context, request);
    }

private:
    using Post = int (*)(const kernel_client*, const char*, char*, unsigned long);

    std::string post(Post post, const std::string& request) const {
        std::vector<char> response(1024 * 1024, '\0');
        const int status = post(&client_, request.c_str(), response.data(),
            static_cast<unsigned long>(response.size()));
        if (status < 200 || status >= 300) {
            throw std::runtime_error("Kernel transport status " + std::to_string(status));
        }
        return std::string(response.data());
    }

    kernel_client client_;
};

} // namespace ai_development_kernel
