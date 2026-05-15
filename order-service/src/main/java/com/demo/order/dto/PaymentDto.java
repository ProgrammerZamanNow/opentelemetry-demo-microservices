package com.demo.order.dto;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import com.fasterxml.jackson.annotation.JsonProperty;

import java.math.BigDecimal;

@JsonIgnoreProperties(ignoreUnknown = true)
public record PaymentDto(
        Long id,
        @JsonProperty("order_id") Long orderId,
        String customer,
        BigDecimal amount,
        String method,
        String status
) {
}
