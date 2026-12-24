#include "pipeline.hpp"

namespace ega::app::pipeline
{
    void init(Robot& robot, Context& context)
    {
        // 关闸、唤醒执行器并逐台确认在线，等待期间持续补零和喂狗，超时直接重启。
        // 返回时闸门仍然关着。
        robot.start();

        // 允许出力。需要等条件时删掉这一行，改在条件满足时再调用，
        // 例如在 pipeline::update 里确认裁判系统在线后 robot.set_output_allowed(true)。
        robot.set_output_allowed(true);

        // 用户初始化：估计器、控制器、Context。
        (void)context;
    }
}
