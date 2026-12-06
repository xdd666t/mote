/**
 * 全仓统一弹层体系出口：
 * 底层由 @radix-ui/react-dialog（声明式）与 fe-smart-dialog（命令式与全局反馈）双内核协同驱动，
 * 上层所有壳层与业务工坊统一经由本模块消费，禁止直接耦合底层库。
 */
export * from "./overlay";
