#pragma once

#include <cstdint>

namespace ega::app
{
    /// 示例 Context：只演示字段组织方式，按实际项目替换。
    struct Context
    {
        /// 当前控制周期；stamp 由 Pipeline 任务维护。
        struct Cycle
        {
            std::uint32_t stamp{0U};
            /// 距上一次控制周期的实际时间，单位秒。
            float         dt{0.0F};
        };

        /// 示例输入；input 阶段写入，update 阶段只读。
        struct ExampleInput
        {
            bool example_remote_calibrate{false};
            bool example_calibrated{false};
            bool example_target_lost{false};
            bool example_reset{false};
        };

        /// 示例目标；update 阶段写入，output 阶段消费。
        struct ExampleTarget
        {
            float example_speed{0.0F};
        };

        Cycle         cycle{};
        ExampleInput  example_input{};
        ExampleTarget example_target{};
    };
}
