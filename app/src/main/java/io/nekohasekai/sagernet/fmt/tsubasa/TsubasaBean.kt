package io.nekohasekai.sagernet.fmt.tsubasa

import moe.matsuri.nb4a.proxy.config.ConfigBean

// Use the existing config record so old backups and the Room schema stay compatible.
fun TsubasaProfile.asConfigBean(target: ConfigBean = ConfigBean()): ConfigBean {
    target.name = name
    target.type = TsubasaProfile.KIND
    target.serverAddress = host
    target.serverPort = port
    target.config = toJson()
    target.initializeDefaultValues()
    return target
}

fun ConfigBean.asTsubasa(): TsubasaProfile {
    require(isTsubasa)
    return TsubasaProfile.fromJson(config, name.orEmpty())
}
