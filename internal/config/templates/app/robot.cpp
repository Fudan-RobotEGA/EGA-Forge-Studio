#include "robot.hpp"

#include "FreeRTOS.h"
#include "task.h"

#include "bsp/iwdg.hpp"
#include "comm/comm.hpp"
#include "debug/buzzer.hpp"
#include "debug/debug.hpp"
#include "generated/var_table_generated.hpp"

namespace ega::app
{
    Robot::Robot() : EGA_ROBOT_DEVICE_CONSTRUCTOR_INITIALIZERS
    {
    }

    bool Robot::init()
    {
        EGA_ROBOT_DEVICE_INIT
        return true;
    }

    void Robot::update()
    {
        EGA_ROBOT_DEVICE_UPDATE
        EGA_ROBOT_DEVICE_TICK
    }

    void Robot::service()
    {
        ega::comm::rx_poll();
        ega::debug::rx_poll_all();
        ega::generated::var_table::apply();
        zero_all();
        update();
        ega::debug::tx_poll_once();
        ega::debug::buzzer::poll();
        ega::bsp::iwdg::feed();
        vTaskDelay(pdMS_TO_TICKS(1U));
    }
}
