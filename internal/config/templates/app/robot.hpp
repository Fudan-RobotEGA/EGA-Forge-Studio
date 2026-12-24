#pragma once

#include <cstdint>

#include "bsp/dwt.hpp"
#include "generated/device_instances_generated.hpp"
#include "generated/fsm_robots_generated.hpp"

namespace ega::app
{
    class Robot
    {
    public:
        Robot();
        Robot(const Robot&) = delete;
        Robot& operator=(const Robot&) = delete;
        bool init();
        void update();

        void start();
        template <typename Ready>
        bool wait_for(Ready&& ready, std::uint32_t timeout_ms = 1000U)
        {
            const std::uint64_t deadline =
                ega::bsp::dwt::time_us() +
                static_cast<std::uint64_t>(timeout_ms) * 1000U;
            while (!ready())
            {
                if (ega::bsp::dwt::time_us() >= deadline)
                {
                    return false;
                }
                service();
            }
            return true;
        }

        bool safety_update();
        void safety_output();
        bool set_output_allowed(bool allowed);
        bool output_allowed() const;

        EGA_ROBOT_DEVICE_MEMBERS

        EGA_ROBOT_FSM_MEMBERS

    private:
        void service();
        void disable_all();
        void restore_all();
        void wake_all();
        void zero_all();
        bool begin_fault();
        void advance_restart();

        enum class FaultState
        {
            none,
            draining,
        };

        bool          output_allowed_{false};
        FaultState    fault_state_{FaultState::none};
        std::uint16_t restart_countdown_{0};
    };
}

#include "generated/robot_safety_generated.hpp"
